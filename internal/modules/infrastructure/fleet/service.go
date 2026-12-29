package fleet

import (
	"context"

	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetFleetPods(ctx context.Context, tenantID int64, startMs, endMs int64, host string) ([]FleetPod, error) {
	rows, err := s.repo.QueryFleetPods(ctx, tenantID, startMs, endMs, host)
	if err != nil {
		return nil, err
	}
	out := make([]FleetPod, len(rows))
	for i, r := range rows {
		errorRate, avgLatency := metrics.REDDerivations(r.RequestCount, r.ErrorCount, r.DurationMsSum)
		out[i] = FleetPod{
			Pod:          r.Pod,
			Host:         r.Host,
			Services:     nullable.OrEmpty(r.Services),
			RequestCount: int64(r.RequestCount),
			ErrorCount:   int64(r.ErrorCount),
			ErrorRate:    errorRate,
			AvgMs:        avgLatency,
			P95Ms:        r.P95LatencyMs,
			LastSeenMs:   r.LastSeen.UnixMilli(),
		}
	}
	return out, nil
}
