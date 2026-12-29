package endpoints

import (
	"context"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/services/redfleet/shared"
	"github.com/optikklabs/query/internal/shared/metrics"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetTopEndpointsCombined(
	ctx context.Context, f shared.Filters, limit int, cursorIn *TopEndpointsCursor,
) (PaginatedEndpoints, error) {
	rows, err := s.repo.GetTopEndpointsCombined(ctx, f, limit+1, cursorIn)
	if err != nil {
		return PaginatedEndpoints{}, err
	}

	rows, pageInfo := cursor.Paginate(rows, limit, func(r TopEndpointRow) string {
		return cursor.Encode(TopEndpointsCursor{
			TotalCount: r.TotalCount, ServiceName: r.ServiceName, OperationName: r.OperationName,
			SpanKind: r.SpanKind, HTTPRoute: r.HTTPRoute, HTTPMethod: r.HTTPMethod, RPCSystem: r.RPCSystem,
		})
	})

	durationSec, err := shared.WindowSeconds(f)
	if err != nil {
		return PaginatedEndpoints{}, err
	}
	results := make([]TopEndpoint, len(rows))
	for i, row := range rows {
		results[i], err = toTopEndpoint(row, durationSec)
		if err != nil {
			return PaginatedEndpoints{}, err
		}
	}

	return PaginatedEndpoints{Results: results, PageInfo: pageInfo}, nil
}

func (s *Service) GetTopDBQueries(
	ctx context.Context, f shared.Filters, limit int, cursorIn *TopEndpointsCursor,
) (PaginatedDBQueries, error) {
	rows, err := s.repo.GetTopDBQueriesCombined(ctx, f, limit+1, cursorIn)
	if err != nil {
		return PaginatedDBQueries{}, err
	}

	rows, pageInfo := cursor.Paginate(rows, limit, func(r TopDBQueryRow) string {
		return cursor.Encode(TopEndpointsCursor{
			TotalCount: r.TotalCount, ServiceName: r.ServiceName,
			OperationName: r.OperationName, DBSystem: r.DBSystem,
		})
	})

	durationSec, err := shared.WindowSeconds(f)
	if err != nil {
		return PaginatedDBQueries{}, err
	}
	results := make([]TopDBQuery, len(rows))
	for i, row := range rows {
		results[i], err = toTopDBQuery(row, durationSec)
		if err != nil {
			return PaginatedDBQueries{}, err
		}
	}

	return PaginatedDBQueries{Results: results, PageInfo: pageInfo}, nil
}

func (s *Service) GetOperationBaseline(
	ctx context.Context, tenantID int64, startMs, endMs int64, serviceName, operationName string,
) (OperationBaseline, error) {
	row, err := s.repo.GetOperationBaseline(ctx, tenantID, startMs, endMs, serviceName, operationName)
	if err != nil {
		return OperationBaseline{}, err
	}
	var p50, p95, p99 *float64
	if row.SpanCount > 0 {
		if p50, err = shared.FinitePtr(row.P50Ms, "redfleet.baseline.p50"); err != nil {
			return OperationBaseline{}, err
		}
		if p95, err = shared.FinitePtr(row.P95Ms, "redfleet.baseline.p95"); err != nil {
			return OperationBaseline{}, err
		}
		if p99, err = shared.FinitePtr(row.P99Ms, "redfleet.baseline.p99"); err != nil {
			return OperationBaseline{}, err
		}
	}
	return OperationBaseline{
		ServiceName:   serviceName,
		OperationName: operationName,
		P50Ms:         p50,
		P95Ms:         p95,
		P99Ms:         p99,
		SpanCount:     int64(row.SpanCount),
	}, nil
}

func toTopDBQuery(row TopDBQueryRow, durationSec float64) (TopDBQuery, error) {
	red, err := redMetrics(row.TotalCount, row.ErrorCount, row.P50Ms, row.P95Ms, row.P99Ms, durationSec)
	if err != nil {
		return TopDBQuery{}, err
	}
	return TopDBQuery{OperationName: row.OperationName, ServiceName: row.ServiceName, DBSystem: row.DBSystem, REDMetrics: red}, nil
}

func toTopEndpoint(row TopEndpointRow, durationSec float64) (TopEndpoint, error) {
	red, err := redMetrics(row.TotalCount, row.ErrorCount, row.P50Ms, row.P95Ms, row.P99Ms, durationSec)
	if err != nil {
		return TopEndpoint{}, err
	}
	return TopEndpoint{
		OperationName: row.OperationName, ServiceName: row.ServiceName, SpanKind: row.SpanKind,
		HTTPRoute: row.HTTPRoute, HTTPMethod: row.HTTPMethod, RPCSystem: row.RPCSystem, REDMetrics: red,
	}, nil
}

func redMetrics(total, errors uint64, p50Raw, p95Raw, p99Raw, durationSec float64) (REDMetrics, error) {
	var p50, p95, p99 *float64
	if total > 0 {
		var err error
		if p50, err = shared.FinitePtr(p50Raw, "redfleet.p50"); err != nil {
			return REDMetrics{}, err
		}
		if p95, err = shared.FinitePtr(p95Raw, "redfleet.p95"); err != nil {
			return REDMetrics{}, err
		}
		if p99, err = shared.FinitePtr(p99Raw, "redfleet.p99"); err != nil {
			return REDMetrics{}, err
		}
	}
	return REDMetrics{
		RPS: float64(total) / durationSec, ErrorRate: metrics.Percentage(errors, total),
		ErrorCount: int64(errors), TotalCount: int64(total),
		P50Ms: p50, P95Ms: p95, P99Ms: p99,
	}, nil
}
