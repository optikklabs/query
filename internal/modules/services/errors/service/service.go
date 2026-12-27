package service

import (
	"context"
	"slices"
	"time"

	"github.com/optikklabs/query/internal/infra/cursor"
	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/services/errors/models"
	"github.com/optikklabs/query/internal/modules/services/errors/repository"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Service struct {
	repo *repository.Repository
}

func NewService(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetServiceErrorRate(ctx context.Context, tenantID int64, startMs, endMs int64, serviceName string) ([]models.TimeSeriesPoint, error) {
	raw, err := s.repo.ServiceErrorRateRows(ctx, tenantID, startMs, endMs, serviceName)
	if err != nil {
		return nil, err
	}
	return fillServicePoints(startMs, endMs, serviceName, raw,
		func(t time.Time, row models.RawServiceRateRow, _ bool) models.TimeSeriesPoint {
			total, errs := int64(row.RequestCount), int64(row.ErrorCount)
			return models.TimeSeriesPoint{
				TimestampMs:  t.UnixMilli(),
				RequestCount: total,
				ErrorCount:   errs,
				ErrorRate:    metrics.Percentage(errs, total),
				AvgMs:        metrics.AvgLatency(row.DurationMsSum, row.RequestCount),
			}
		}), nil
}

// fillServicePoints densifies rate rows into per-service series: one series
// for a named service, or one per non-empty service in the rows otherwise.
func fillServicePoints(
	startMs, endMs int64, serviceName string, raw []models.RawServiceRateRow,
	point func(t time.Time, row models.RawServiceRateRow, ok bool) models.TimeSeriesPoint,
) []models.TimeSeriesPoint {
	grain := timebucket.DisplayGrain(endMs - startMs)
	at := func(r models.RawServiceRateRow) time.Time { return r.BucketAt }

	if serviceName != "" {
		points := timebucket.FillGaps(startMs, endMs, grain, raw, at, point)
		for i := range points {
			points[i].ServiceName = serviceName
		}
		return points
	}

	named := make([]models.RawServiceRateRow, 0, len(raw))
	for _, row := range raw {
		if row.Service != "" {
			named = append(named, row)
		}
	}
	services, _, series := timebucket.FillGapsKeyed(startMs, endMs, grain, named,
		func(r models.RawServiceRateRow) string { return r.Service }, at, point)
	for i, svc := range services {
		for j := range series[i] {
			series[i][j].ServiceName = svc
		}
	}
	return slices.Concat(series...)
}

// errGroupNotFound answers group lookups with no errors in the window.
var errGroupNotFound = errorcode.NotFoundError{Msg: "error group has no occurrences in the selected range"}

func (s *Service) GetErrorGroupDetail(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) (models.ErrorGroupDetail, error) {
	row, err := s.repo.ErrorGroupDetailRow(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return models.ErrorGroupDetail{}, dbutil.NoRowsAs(err, errGroupNotFound)
	}
	return models.ErrorGroupDetail{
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

func (s *Service) GetErrorGroupLatestOccurrence(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) (models.ErrorLatestOccurrence, error) {
	row, err := s.repo.ErrorGroupLatestOccurrenceRow(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return models.ErrorLatestOccurrence{}, dbutil.NoRowsAs(err, errGroupNotFound)
	}
	return models.ErrorLatestOccurrence{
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

func (s *Service) GetErrorGroupFacets(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) ([]models.ErrorFacetGroup, error) {
	rows, err := s.repo.ErrorGroupFacetRowsAll(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return nil, err
	}

	byDim := make(map[string][]models.RawFacetDimRow)
	totDim := make(map[string]int64)
	for _, r := range rows {
		byDim[r.Dim] = append(byDim[r.Dim], r)
		totDim[r.Dim] += int64(r.Count)
	}

	groups := make([]models.ErrorFacetGroup, 0, len(facetColumns))
	for _, col := range facetColumns {
		dimRows := byDim[col]
		if len(dimRows) == 0 {
			continue
		}
		total := int64(dimRows[0].Total)
		facets := make([]models.ErrorFacet, 0, len(dimRows)+1)
		for _, r := range dimRows {
			cnt := int64(r.Count)
			facets = append(facets, models.ErrorFacet{
				Name:  r.Value,
				Count: cnt,
				Pct:   metrics.Percentage(cnt, total),
			})
		}
		if rest := total - totDim[col]; rest > 0 {
			facets = append(facets, models.ErrorFacet{Name: "Other", Count: rest, Pct: metrics.Percentage(rest, total)})
		}
		groups = append(groups, models.ErrorFacetGroup{Key: col, Facets: facets})
	}
	return groups, nil
}

func (s *Service) GetErrorGroupTraces(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string, limit int, cursorIn *models.ErrorTracesCursor) (models.PaginatedErrorTraces, error) {
	raw, err := s.repo.ErrorGroupTraceRows(ctx, tenantID, startMs, endMs, groupID, limit+1, cursorIn)
	if err != nil {
		return models.PaginatedErrorTraces{}, err
	}
	raw, pageInfo := cursor.Paginate(raw, limit, func(r models.RawErrorGroupTraceRow) string {
		return cursor.Encode(models.ErrorTracesCursor{Timestamp: r.Timestamp, SpanID: r.SpanID})
	})
	traces := make([]models.ErrorGroupTrace, len(raw))
	for i, row := range raw {
		traces[i] = models.ErrorGroupTrace{
			TraceID:     row.TraceID,
			SpanID:      row.SpanID,
			TimestampMs: row.Timestamp.UnixMilli(),
			DurationMs:  row.DurationMs,
			Status:      row.StatusCode,
		}
	}
	return models.PaginatedErrorTraces{Results: traces, PageInfo: pageInfo}, nil
}

func (s *Service) GetErrorGroupTimeseries(ctx context.Context, tenantID int64, startMs, endMs int64, groupID string) ([]models.ErrorCountPoint, error) {
	raw, err := s.repo.ErrorGroupTimeseriesRows(ctx, tenantID, startMs, endMs, groupID)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(endMs - startMs)
	return timebucket.FillGaps(startMs, endMs, grain, raw,
		func(r models.RawTimeBucketCountRow) time.Time { return r.BucketAt },
		func(t time.Time, row models.RawTimeBucketCountRow, _ bool) models.ErrorCountPoint {
			return models.ErrorCountPoint{TimestampMs: t.UnixMilli(), ErrorCount: int64(row.Count)}
		}), nil
}

func (s *Service) GetErrorHotspot(ctx context.Context, tenantID int64, startMs, endMs int64) ([]models.ErrorHotspotCell, error) {
	raw, err := s.repo.ErrorHotspotRows(ctx, tenantID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	cells := make([]models.ErrorHotspotCell, len(raw))
	for i, row := range raw {
		cells[i] = models.ErrorHotspotCell{
			ServiceName:   row.ServiceName,
			OperationName: row.OperationName,
			GroupID:       row.GroupID,
			ErrorCount:    int64(row.ErrorCount),
		}
	}
	return cells, nil
}
