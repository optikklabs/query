package explorer

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/nullable"
)

var scalarFields = map[string]struct{}{
	"service":     {},
	"operation":   {},
	"http_method": {},
	"http_status": {},
	"status":      {},
	"environment": {},
}

func IsScalarField(field string) bool {
	_, ok := scalarFields[field]
	return ok
}

type TraceRepository interface {
	Query(ctx context.Context, req QueryRequest, cur *TraceCursor) ([]traceIndexRowDTO, error)
	EnrichTraces(ctx context.Context, tenantID int64, traceIDs []string, start, end time.Time) ([]traceAggRow, error)
	QueryFacets(ctx context.Context, req FacetsRequest) ([]facetDimRow, error)
	QueryTrend(ctx context.Context, req TrendRequest) ([]trendRow, error)
	SuggestAttribute(ctx context.Context, tenantID int64, start, end int64, attrKey, prefix string, limit int) ([]suggestionRow, error)
	SuggestScalar(ctx context.Context, tenantID int64, start, end int64, field, prefix string, limit int) ([]suggestionRow, error)
}

type Service struct {
	repo TraceRepository
}

func NewService(repo TraceRepository) *Service {
	return &Service{repo: repo}
}

const (
	defaultQueryLimit   = 50
	maxQueryLimit       = 500
	defaultSuggestLimit = 10
	maxSuggestLimit     = 50
)

func (s *Service) Query(ctx context.Context, req QueryRequest) (QueryResponse, error) {
	limit, err := filterutil.Limit(req.Limit, defaultQueryLimit, maxQueryLimit)
	if err != nil {
		return QueryResponse{}, err
	}
	req.Limit = limit
	cur, err := cursor.Decode[TraceCursor](req.Cursor)
	if err != nil {
		return QueryResponse{}, err
	}
	rows, err := s.repo.Query(ctx, req, cur)
	if err != nil {
		return QueryResponse{}, err
	}
	rows, pageInfo := cursor.Paginate(rows, limit, func(last traceIndexRowDTO) string {
		return cursor.Encode(TraceCursor{Timestamp: last.StartTime.UTC(), TraceID: last.TraceID, SpanID: last.SpanID})
	})
	aggs, err := s.enrichPage(ctx, req, rows)
	if err != nil {
		return QueryResponse{}, err
	}
	return QueryResponse{
		Results:  mapTraces(rows, aggs),
		PageInfo: pageInfo,
	}, nil
}

func (s *Service) enrichPage(ctx context.Context, req QueryRequest, rows []traceIndexRowDTO) (map[string]traceAggRow, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	ids := traceIDsOf(rows)
	aggList, err := s.repo.EnrichTraces(ctx, req.TenantID, ids, time.UnixMilli(req.StartMs), time.UnixMilli(req.EndMs))
	if err != nil {
		return nil, err
	}
	aggs := make(map[string]traceAggRow, len(aggList))
	for _, a := range aggList {
		aggs[a.TraceID] = a
	}
	return aggs, nil
}

func traceIDsOf(rows []traceIndexRowDTO) []string {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.TraceID
	}
	return ids
}

func mapTrace(d traceIndexRowDTO, agg traceAggRow, ok bool) Trace {
	t := Trace{
		TraceID:        d.TraceID,
		StartMs:        d.StartTime.UnixMilli(),
		EndMs:          d.StartTime.Add(time.Duration(d.DurationNs)).UnixMilli(),
		DurationMs:     float64(d.DurationNs) / 1_000_000,
		RootService:    d.RootService,
		RootOperation:  d.RootOperation,
		RootStatus:     d.RootStatus,
		RootHTTPMethod: d.RootHTTPMethod,
		RootHTTPStatus: d.RootHTTPStatus,
		RootEndpoint:   d.RootEndpoint,
		Environment:    d.Environment,
		SpanCount:      1,
		ServiceSet:     []string{d.RootService},
	}
	if !ok {
		t.Incomplete = true
		if d.RootError || d.RootStatus == "ERROR" {
			t.HasError = true
			t.ErrorCount = 1
		}
		return t
	}
	t.StartMs = agg.StartTime.UnixMilli()
	t.EndMs = agg.EndTime.UnixMilli()
	t.DurationMs = float64(agg.EndTime.Sub(agg.StartTime).Nanoseconds()) / 1_000_000
	t.SpanCount = uint32(agg.SpanCount)
	t.ErrorCount = uint32(agg.ErrorCount)
	t.HasError = agg.ErrorCount > 0
	t.ServiceSet = nullable.OrEmpty(agg.ServiceSet)
	return t
}

func mapTraces(rows []traceIndexRowDTO, aggs map[string]traceAggRow) []Trace {
	out := make([]Trace, len(rows))
	for i, r := range rows {
		agg, ok := aggs[r.TraceID]
		out[i] = mapTrace(r, agg, ok)
	}
	return out
}

func (s *Service) QueryFacets(ctx context.Context, req FacetsRequest) (Facets, error) {
	rows, err := s.repo.QueryFacets(ctx, req)
	if err != nil {
		return Facets{}, err
	}
	return pivotFacets(rows), nil
}

func pivotFacets(rows []facetDimRow) Facets {
	f := Facets{
		Service:    []FacetBucket{},
		Operation:  []FacetBucket{},
		HTTPMethod: []FacetBucket{},
		HTTPStatus: []FacetBucket{},
		Status:     []FacetBucket{},
	}
	for _, row := range rows {
		b := FacetBucket{Value: row.Value, Count: row.Count}
		switch row.Dim {
		case "service":
			f.Service = append(f.Service, b)
		case "operation":
			f.Operation = append(f.Operation, b)
		case "http_method":
			f.HTTPMethod = append(f.HTTPMethod, b)
		case "http_status":
			f.HTTPStatus = append(f.HTTPStatus, b)
		case "status":
			f.Status = append(f.Status, b)
		}
	}
	return f
}

func (s *Service) QueryTrend(ctx context.Context, req TrendRequest) ([]TrendBucket, error) {
	rows, err := s.repo.QueryTrend(ctx, req)
	if err != nil {
		return nil, err
	}
	out := make([]TrendBucket, len(rows))
	for i, r := range rows {
		out[i] = TrendBucket{
			TimeBucketMs: r.TimeBucket.UnixMilli(),
			Total:        r.Total,
			Errors:       r.Errors,
		}
	}
	return out, nil
}

func (s *Service) Suggest(ctx context.Context, req SuggestRequest, tenantID int64) (contracts.ItemsResponse[Suggestion], error) {
	limit, err := filterutil.Limit(req.Limit, defaultSuggestLimit, maxSuggestLimit)
	if err != nil {
		return contracts.ItemsResponse[Suggestion]{}, err
	}
	rows, err := s.fetchSuggest(ctx, tenantID, req, limit)
	if err != nil {
		return contracts.ItemsResponse[Suggestion]{}, err
	}
	return contracts.ItemsResponse[Suggestion]{Items: rows}, nil
}

func (s *Service) fetchSuggest(ctx context.Context, tenantID int64, req SuggestRequest, limit int) ([]Suggestion, error) {
	var rows []suggestionRow
	var err error
	switch {
	case strings.HasPrefix(req.Field, "@"):
		rows, err = s.repo.SuggestAttribute(ctx, tenantID, req.StartMs, req.EndMs, req.Field, req.Prefix, limit)
	case !IsScalarField(req.Field):
		return nil, errorcode.ValidationError{Msg: fmt.Sprintf("suggest: unknown scalar field %q", req.Field)}
	default:
		rows, err = s.repo.SuggestScalar(ctx, tenantID, req.StartMs, req.EndMs, req.Field, req.Prefix, limit)
	}
	if err != nil {
		return nil, err
	}
	return filterutil.MapSuggestionRows(rows), nil
}
