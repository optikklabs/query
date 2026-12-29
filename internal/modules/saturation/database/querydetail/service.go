package querydetail

import (
	"context"
	"strings"

	"github.com/optikklabs/query/internal/modules/saturation/database/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetSummary(ctx context.Context, tenantID, startMs, endMs int64, hash string, f shared.Filters) (QuerySummary, error) {
	raw, err := s.repo.GetSummary(ctx, tenantID, startMs, endMs, hash, f)
	if err != nil {
		return QuerySummary{}, err
	}
	if raw.CallCount == 0 {
		return QuerySummary{}, errorcode.NotFoundError{Msg: "query not found in the selected range"}
	}
	out := QuerySummary{
		QueryHash:      hash,
		QueryText:      raw.QueryText,
		DBSystem:       raw.DbSystem,
		CollectionName: raw.CollectionName,
		OperationName:  operationName(raw.QueryText),
		CallCount:      int64(raw.CallCount),
		ErrorCount:     int64(raw.ErrorCount),
		AvgRows:        raw.AvgRows,
		Services:       []ServiceCalls{},
	}
	if len(raw.QS) >= 3 {
		p50, p95, p99 := raw.QS[0], raw.QS[1], raw.QS[2]
		out.P50Ms, out.P95Ms, out.P99Ms = &p50, &p95, &p99
	}
	out.AvgMs = raw.TotalTimeMs / float64(raw.CallCount)
	out.TotalTimeMs = raw.TotalTimeMs

	services, err := s.repo.GetServices(ctx, tenantID, startMs, endMs, hash, f)
	if err != nil {
		return QuerySummary{}, err
	}
	for _, sv := range services {
		out.Services = append(out.Services, ServiceCalls{Service: sv.Service, CallCount: int64(sv.CallCount)})
	}
	return out, nil
}

// operationName is the statement's leading keyword (SELECT, INSERT, ...).
func operationName(queryText string) string {
	if fields := strings.Fields(queryText); len(fields) > 0 {
		return strings.ToUpper(fields[0])
	}
	return ""
}

func (s *Service) GetTimeseries(ctx context.Context, tenantID, startMs, endMs int64, hash string, f shared.Filters) ([]QueryTimeseriesPoint, error) {
	rows, err := s.repo.GetTimeseries(ctx, tenantID, startMs, endMs, hash, f)
	if err != nil {
		return nil, err
	}
	out := make([]QueryTimeseriesPoint, len(rows))
	for i, r := range rows {
		avg, p99 := r.AvgMs, r.P99Ms
		out[i] = QueryTimeseriesPoint{
			TimeBucketMs: r.BucketAt.UnixMilli(),
			CallCount:    int64(r.CallCount),
			ErrorCount:   int64(r.ErrorCount),
			AvgMs:        &avg,
			P99Ms:        &p99,
		}
	}
	return out, nil
}

func (s *Service) GetExecutions(ctx context.Context, tenantID, startMs, endMs int64, hash string, f shared.Filters, limit int) ([]QueryExecution, error) {
	rows, err := s.repo.GetExecutions(ctx, tenantID, startMs, endMs, hash, f, limit)
	if err != nil {
		return nil, err
	}
	out := make([]QueryExecution, len(rows))
	for i, r := range rows {
		out[i] = QueryExecution{
			TimestampMs: r.Timestamp.UnixMilli(),
			TraceID:     r.TraceID,
			SpanID:      r.SpanID,
			DurationMs:  r.DurationMs,
			IsError:     r.IsError != 0,
			Service:     r.Service,
			Host:        r.Host,
			Rows:        r.Rows,
		}
	}
	return out, nil
}
