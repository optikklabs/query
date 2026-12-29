package trends

import (
	"context"
	"fmt"

	"github.com/optikklabs/query/internal/modules/logs/shared"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Summary(ctx context.Context, f shared.Filters) (Summary, error) {
	row, err := s.repo.Summary(ctx, f)
	if err != nil {
		return Summary{}, fmt.Errorf("logs.Summary: %w", err)
	}
	return Summary(row), nil
}

func (s *Service) Trend(ctx context.Context, f shared.Filters) ([]TrendBucket, error) {
	rows, err := s.repo.Trend(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("logs.Trend: %w", err)
	}
	out := make([]TrendBucket, len(rows))
	for i, r := range rows {
		out[i] = TrendBucket{
			TimeBucketMs: r.TimeBucket.UnixMilli(),
			Total:        r.Total,
			Error:        r.Error,
			Warn:         r.Warn,
			Info:         r.Info,
			Debug:        r.Debug,
			Unset:        r.Total - r.Error - r.Warn - r.Info - r.Debug,
		}
	}
	return out, nil
}
