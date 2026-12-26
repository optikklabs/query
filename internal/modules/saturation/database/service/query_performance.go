package service

import (
	"context"

	"github.com/optikklabs/query/internal/modules/saturation/database/models"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

func percentilePair(qs []float64, callCount uint64, label string) (*float64, *float64, error) {
	hasData := callCount > 0
	p95, err := spanstats.FiniteQuantile(qs, 0, hasData, label+".p95Ms")
	if err != nil {
		return nil, nil, err
	}
	p99, err := spanstats.FiniteQuantile(qs, 1, hasData, label+".p99Ms")
	if err != nil {
		return nil, nil, err
	}
	return p95, p99, nil
}

func (s *Service) GetQueryPerformanceCatalogue(
	ctx context.Context,
	tenantID, startMs, endMs int64,
	dbSystem string,
) (models.QueryPerformanceCatalogue, error) {
	collectionRows, queryRows, err := s.repo.GetQueryCatalogue(ctx, tenantID, startMs, endMs, dbSystem)
	if err != nil {
		return models.QueryPerformanceCatalogue{}, err
	}
	response := models.QueryPerformanceCatalogue{
		Collections: []models.QueryPerformanceCollection{},
		Queries:     []models.QueryPerformanceOption{},
	}
	for _, row := range collectionRows {
		p95, p99, err := percentilePair(row.QS, row.CallCount, "database.catalogue.collection")
		if err != nil {
			return models.QueryPerformanceCatalogue{}, err
		}
		response.Collections = append(response.Collections, models.QueryPerformanceCollection{
			Name:       row.Name,
			QueryCount: int64(row.QueryCount),
			CallCount:  int64(row.CallCount),
			P95Ms:      p95,
			P99Ms:      p99,
		})
	}
	for _, row := range queryRows {
		p95, p99, err := percentilePair(row.QS, row.CallCount, "database.catalogue.query")
		if err != nil {
			return models.QueryPerformanceCatalogue{}, err
		}
		response.Queries = append(response.Queries, models.QueryPerformanceOption{
			QueryHash:      row.QueryHash,
			QueryLabel:     row.QueryLabel,
			CollectionName: row.CollectionName,
			CallCount:      int64(row.CallCount),
			P95Ms:          p95,
			P99Ms:          p99,
		})
	}
	if len(queryRows) > 0 {
		response.TotalQueries = int64(queryRows[0].TotalQueries)
	}
	response.Truncated = response.TotalQueries > int64(len(response.Queries))
	return response, nil
}

func (s *Service) GetQueryPerformanceSeries(
	ctx context.Context,
	tenantID, startMs, endMs int64,
	dbSystem, collection, queryHash string,
	limit int,
) (models.QueryPerformanceResponse, error) {
	queries, truncated, err := s.repo.GetRankedQueries(
		ctx, tenantID, startMs, endMs, dbSystem, collection, queryHash, limit,
	)
	if err != nil {
		return models.QueryPerformanceResponse{}, err
	}
	hashes := make([]string, len(queries))
	for i, query := range queries {
		hashes[i] = query.QueryHash
	}
	points, err := s.repo.GetQuerySeriesPoints(ctx, tenantID, startMs, endMs, dbSystem, collection, hashes)
	if err != nil {
		return models.QueryPerformanceResponse{}, err
	}
	response := models.QueryPerformanceResponse{
		BucketSizeSeconds: int64(timebucket.DisplayGrain(endMs - startMs).Seconds()),
		Series:            make([]models.QueryPerformanceSeries, len(queries)),
		Truncated:         truncated,
	}
	indexByHash := make(map[string]int, len(queries))
	for i, query := range queries {
		indexByHash[query.QueryHash] = i
		response.Series[i] = models.QueryPerformanceSeries{
			QueryHash:      query.QueryHash,
			QueryLabel:     query.QueryLabel,
			CollectionName: query.CollectionName,
			CallCount:      int64(query.CallCount),
			Points:         []models.QueryPerformancePoint{},
		}
	}
	for _, row := range points {
		index, ok := indexByHash[row.QueryHash]
		if !ok {
			continue
		}
		p50, err := spanstats.FiniteQuantile(row.QS, 0, true, "database.series.p50Ms")
		if err != nil {
			return models.QueryPerformanceResponse{}, err
		}
		p95, err := spanstats.FiniteQuantile(row.QS, 1, true, "database.series.p95Ms")
		if err != nil {
			return models.QueryPerformanceResponse{}, err
		}
		p99, err := spanstats.FiniteQuantile(row.QS, 2, true, "database.series.p99Ms")
		if err != nil {
			return models.QueryPerformanceResponse{}, err
		}
		response.Series[index].Points = append(response.Series[index].Points, models.QueryPerformancePoint{
			TimeBucketMs: row.BucketAt.UnixMilli(),
			P50Ms:        p50,
			P95Ms:        p95,
			P99Ms:        p99,
			OpsPerSec:    row.OpsPerSec,
		})
	}
	return response, nil
}
