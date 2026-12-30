package groups

import (
	"context"
	"time"

	"github.com/optikklabs/query/internal/infra/cursor"
	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetServiceErrorRate(ctx context.Context, tenantID int64, startMs, endMs int64, serviceName string) ([]TimeSeriesPoint, error) {
	raw, err := s.repo.ServiceErrorRateRows(ctx, tenantID, startMs, endMs, serviceName)
	if err != nil {
		return nil, err
	}
	return buildServiceErrorRatePoints(startMs, endMs, serviceName, raw), nil
}

func toTimeSeriesPoint(t time.Time, service string, row RawServiceRateRow) TimeSeriesPoint {
	total, errs := int64(row.RequestCount), int64(row.ErrorCount)
	return TimeSeriesPoint{
		ServiceName:  service,
		TimestampMs:  t.UnixMilli(),
		RequestCount: total,
		ErrorCount:   errs,
		ErrorRate:    metrics.Percentage(errs, total),
		AvgMs:        metrics.AvgLatency(row.DurationMsSum, row.RequestCount),
	}
}

// buildServiceErrorRatePoints densifies buckets for a single-service chart,
// and returns sparse active rows when querying across all services.
func buildServiceErrorRatePoints(startMs, endMs int64, serviceName string, raw []RawServiceRateRow) []TimeSeriesPoint {
	grain := timebucket.DisplayGrain(endMs - startMs)
	if serviceName != "" {
		return timebucket.FillGaps(startMs, endMs, grain, raw,
			func(r RawServiceRateRow) time.Time { return r.BucketAt },
			func(t time.Time, row RawServiceRateRow, _ bool) TimeSeriesPoint {
				return toTimeSeriesPoint(t, serviceName, row)
			})
	}
	points := make([]TimeSeriesPoint, 0, len(raw))
	for _, row := range raw {
		if row.Service == "" {
			continue
		}
		points = append(points, toTimeSeriesPoint(row.BucketAt.UTC().Truncate(grain), row.Service, row))
	}
	return points
}

// errGroupNotFound answers group lookups with no errors in the window.
var errGroupNotFound = errorcode.NotFoundError{Msg: "error group has no occurrences in the selected range"}

func (s *Service) GetErrorGroupDetail(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) (ErrorGroupDetail, error) {
	row, err := s.repo.ErrorGroupDetailRow(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return ErrorGroupDetail{}, dbutil.NoRowsAs(err, errGroupNotFound)
	}
	return ErrorGroupDetail{
		GroupID:           groupID,
		ServiceName:       row.ServiceName,
		OperationName:     row.OperationName,
		HTTPStatus:        row.HTTPStatusCode,
		ErrorCount:        int64(row.ErrorCount),
		LastOccurrenceMs:  row.LastOccurrence.UnixMilli(),
		FirstOccurrenceMs: row.FirstOccurrence.UnixMilli(),
		ExceptionType:     row.ExceptionType,
	}, nil
}

var facetColumns = []string{"service_version", "environment", "pod", "http_route"}

func (s *Service) GetErrorGroupLatestOccurrence(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) (ErrorLatestOccurrence, error) {
	row, err := s.repo.ErrorGroupLatestOccurrenceRow(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return ErrorLatestOccurrence{}, dbutil.NoRowsAs(err, errGroupNotFound)
	}
	return ErrorLatestOccurrence{
		TraceID:        row.TraceID,
		SpanID:         row.SpanID,
		TimestampMs:    row.Timestamp.UnixMilli(),
		DurationMs:     row.DurationMs,
		StatusMessage:  row.ExceptionMessage,
		Stacktrace:     row.StackTrace,
		HTTPMethod:     row.HTTPMethod,
		HTTPRoute:      row.HTTPRoute,
		HTTPStatus:     row.HTTPStatusCode,
		ServiceVersion: row.ServiceVersion,
		Environment:    row.Environment,
		Pod:            row.Pod,
		Host:           row.Host,
	}, nil
}

func (s *Service) GetErrorGroupFacets(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) ([]ErrorFacetGroup, error) {
	rows, err := s.repo.ErrorGroupFacetRowsAll(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return nil, err
	}

	byDim := make(map[string][]RawFacetDimRow)
	totDim := make(map[string]int64)
	for _, r := range rows {
		byDim[r.Dim] = append(byDim[r.Dim], r)
		totDim[r.Dim] += int64(r.Count)
	}

	groups := make([]ErrorFacetGroup, 0, len(facetColumns))
	for _, col := range facetColumns {
		dimRows := byDim[col]
		if len(dimRows) == 0 {
			continue
		}
		total := int64(dimRows[0].Total)
		facets := make([]ErrorFacet, 0, len(dimRows)+1)
		for _, r := range dimRows {
			cnt := int64(r.Count)
			facets = append(facets, ErrorFacet{
				Name:  r.Value,
				Count: cnt,
				Pct:   metrics.Percentage(cnt, total),
			})
		}
		if rest := total - totDim[col]; rest > 0 {
			facets = append(facets, ErrorFacet{Name: "Other", Count: rest, Pct: metrics.Percentage(rest, total)})
		}
		groups = append(groups, ErrorFacetGroup{Key: col, Facets: facets})
	}
	return groups, nil
}

func (s *Service) GetErrorGroupTraces(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string, limit int, cursorIn *ErrorTracesCursor) (PaginatedErrorTraces, error) {
	raw, err := s.repo.ErrorGroupTraceRows(ctx, tenantID, startMs, endMs, groupID, limit+1, cursorIn)
	if err != nil {
		return PaginatedErrorTraces{}, err
	}
	raw, pageInfo := cursor.Paginate(raw, limit, func(r RawErrorGroupTraceRow) string {
		return cursor.Encode(ErrorTracesCursor{Timestamp: r.Timestamp, SpanID: r.SpanID})
	})
	traces := make([]ErrorGroupTrace, len(raw))
	for i, row := range raw {
		traces[i] = ErrorGroupTrace{
			TraceID:     row.TraceID,
			SpanID:      row.SpanID,
			TimestampMs: row.Timestamp.UnixMilli(),
			DurationMs:  row.DurationMs,
			Status:      row.StatusCode,
		}
	}
	return PaginatedErrorTraces{Results: traces, PageInfo: pageInfo}, nil
}

func (s *Service) GetErrorGroupTimeseries(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) ([]ErrorCountPoint, error) {
	raw, err := s.repo.ErrorGroupTimeseriesRows(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(endMs - startMs)
	return timebucket.FillGaps(startMs, endMs, grain, raw,
		func(r RawTimeBucketCountRow) time.Time { return r.BucketAt },
		func(t time.Time, row RawTimeBucketCountRow, _ bool) ErrorCountPoint {
			return ErrorCountPoint{TimestampMs: t.UnixMilli(), ErrorCount: int64(row.Count)}
		}), nil
}

func (s *Service) GetErrorHotspot(ctx context.Context, tenantID int64, startMs, endMs int64) ([]ErrorHotspotCell, error) {
	raw, err := s.repo.ErrorHotspotRows(ctx, tenantID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	cells := make([]ErrorHotspotCell, len(raw))
	for i, row := range raw {
		cells[i] = ErrorHotspotCell{
			ServiceName:   row.ServiceName,
			OperationName: row.OperationName,
			GroupID:       row.GroupID,
			ErrorCount:    int64(row.ErrorCount),
		}
	}
	return cells, nil
}
