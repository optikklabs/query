package latency

import (
	"context"

	"github.com/optikklabs/query/internal/modules/saturation/database/shared"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetLatencyBySystem(ctx context.Context, tenantID, startMs, endMs int64, f shared.Filters) ([]LatencyTimeSeries, error) {
	rows, err := s.repo.GetLatencyBySystem(ctx, tenantID, startMs, endMs, f)
	if err != nil {
		return nil, err
	}
	out := make([]LatencyTimeSeries, len(rows))
	for i, r := range rows {
		out[i] = LatencyTimeSeries{
			TimeBucketMs: r.BucketAt.UnixMilli(),
			GroupBy:      r.GroupBy,
		}
		if len(r.QS) >= 3 {
			out[i].P50Ms, out[i].P95Ms, out[i].P99Ms = &r.QS[0], &r.QS[1], &r.QS[2]
		}
	}
	return out, nil
}
