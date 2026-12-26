package service

import (
	"context"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/services/redfleet/filter"
	"github.com/optikklabs/query/internal/modules/services/redfleet/models"
)

func (s *Service) GetTopEndpointsCombined(
	ctx context.Context, f filter.Filters, limit int, cursorIn *models.TopEndpointsCursor,
) (models.PaginatedEndpoints, error) {
	rows, err := s.repo.GetTopEndpointsCombined(ctx, f, limit+1, cursorIn)
	if err != nil {
		return models.PaginatedEndpoints{}, err
	}

	rows, pageInfo := cursor.Paginate(rows, limit, func(r models.TopEndpointRow) string {
		return cursor.Encode(models.TopEndpointsCursor{
			TotalCount: r.TotalCount, ServiceName: r.ServiceName, OperationName: r.OperationName,
			SpanKind: r.SpanKind, HTTPRoute: r.HTTPRoute, HTTPMethod: r.HTTPMethod, RPCSystem: r.RPCSystem,
		})
	})

	durationSec, err := windowSeconds(f)
	if err != nil {
		return models.PaginatedEndpoints{}, err
	}
	results := make([]models.TopEndpoint, len(rows))
	for i, row := range rows {
		results[i], err = toTopEndpoint(row, durationSec)
		if err != nil {
			return models.PaginatedEndpoints{}, err
		}
	}

	return models.PaginatedEndpoints{Results: results, PageInfo: pageInfo}, nil
}

func (s *Service) GetTopDBQueries(
	ctx context.Context, f filter.Filters, limit int, cursorIn *models.TopEndpointsCursor,
) (models.PaginatedDBQueries, error) {
	rows, err := s.repo.GetTopDBQueriesCombined(ctx, f, limit+1, cursorIn)
	if err != nil {
		return models.PaginatedDBQueries{}, err
	}

	rows, pageInfo := cursor.Paginate(rows, limit, func(r models.TopDBQueryRow) string {
		return cursor.Encode(models.TopEndpointsCursor{
			TotalCount: r.TotalCount, ServiceName: r.ServiceName,
			OperationName: r.OperationName, DBSystem: r.DBSystem,
		})
	})

	durationSec, err := windowSeconds(f)
	if err != nil {
		return models.PaginatedDBQueries{}, err
	}
	results := make([]models.TopDBQuery, len(rows))
	for i, row := range rows {
		results[i], err = toTopDBQuery(row, durationSec)
		if err != nil {
			return models.PaginatedDBQueries{}, err
		}
	}

	return models.PaginatedDBQueries{Results: results, PageInfo: pageInfo}, nil
}

func (s *Service) GetOperationBaseline(
	ctx context.Context, tenantID int64, startMs, endMs int64, serviceName, operationName string,
) (models.OperationBaseline, error) {
	row, err := s.repo.GetOperationBaseline(ctx, tenantID, startMs, endMs, serviceName, operationName)
	if err != nil {
		return models.OperationBaseline{}, err
	}
	var p50, p95, p99 *float64
	if row.SpanCount > 0 {
		if p50, err = finitePtr(row.P50Ms, "redfleet.baseline.p50"); err != nil {
			return models.OperationBaseline{}, err
		}
		if p95, err = finitePtr(row.P95Ms, "redfleet.baseline.p95"); err != nil {
			return models.OperationBaseline{}, err
		}
		if p99, err = finitePtr(row.P99Ms, "redfleet.baseline.p99"); err != nil {
			return models.OperationBaseline{}, err
		}
	}
	return models.OperationBaseline{
		ServiceName:   serviceName,
		OperationName: operationName,
		P50Ms:         p50,
		P95Ms:         p95,
		P99Ms:         p99,
		SpanCount:     int64(row.SpanCount),
	}, nil
}
