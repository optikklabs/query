package service

import (
	"context"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/saturation/database/filter"
	"github.com/optikklabs/query/internal/modules/saturation/database/models"
	"github.com/optikklabs/query/internal/modules/saturation/database/repository"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

const maxPatternLimit = 200

func (s *Service) QueryPatterns(
	ctx context.Context,
	tenantID, startMs, endMs int64,
	f filter.ExplorerFilters,
	limit int,
	rawCursor string,
) (models.QueryPatternsPage, error) {
	limit, err := filterutil.Limit(limit, repository.DefaultPatternLimit, maxPatternLimit)
	if err != nil {
		return models.QueryPatternsPage{}, err
	}
	cur, err := cursor.Decode[repository.QueryPatternsCursor](rawCursor)
	if err != nil {
		return models.QueryPatternsPage{}, err
	}
	rows, err := s.repo.QueryPatterns(ctx, tenantID, startMs, endMs, f, limit+1, cur)
	if err != nil {
		return models.QueryPatternsPage{}, err
	}
	rows, pageInfo := cursor.Paginate(rows, limit, func(row repository.PatternRaw) string {
		return cursor.Encode(repository.QueryPatternsCursor{
			CallCount:      row.CallCount,
			QueryHash:      row.QueryHash,
			DBSystem:       row.DBSystem,
			CollectionName: row.CollectionName,
		})
	})
	patterns, err := toSlowQueryPatterns(rows)
	if err != nil {
		return models.QueryPatternsPage{}, err
	}
	return models.QueryPatternsPage{
		Results:  patterns,
		PageInfo: pageInfo,
	}, nil
}

func toSlowQueryPatterns(rows []repository.PatternRaw) ([]models.SlowQueryPattern, error) {
	out := make([]models.SlowQueryPattern, len(rows))
	for i, r := range rows {
		hasData := r.CallCount > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, hasData, "database.patterns.p50Ms")
		if err != nil {
			return nil, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, hasData, "database.patterns.p95Ms")
		if err != nil {
			return nil, err
		}
		p99, err := spanstats.FiniteQuantile(r.QS, 2, hasData, "database.patterns.p99Ms")
		if err != nil {
			return nil, err
		}
		out[i] = models.SlowQueryPattern{
			QueryHash:      r.QueryHash,
			QueryText:      r.QueryText,
			DBSystem:       r.DBSystem,
			CollectionName: r.CollectionName,
			P50Ms:          p50,
			P95Ms:          p95,
			P99Ms:          p99,
			CallCount:      int64(r.CallCount),
			ErrorCount:     int64(r.ErrorCount),
		}
	}
	return out, nil
}
