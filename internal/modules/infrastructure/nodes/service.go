package nodes

import (
	"context"

	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetInfrastructureNodes(ctx context.Context, tenantID int64, startMs, endMs int64) ([]InfrastructureNode, error) {
	rows, err := s.repo.QueryInfrastructureNodes(ctx, tenantID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	out := make([]InfrastructureNode, len(rows))
	for i, r := range rows {
		errorRate, avgLatency := metrics.REDDerivations(r.RequestCount, r.ErrorCount, r.DurationMsSum)
		out[i] = InfrastructureNode{
			Host:         r.Host,
			PodCount:     int64(r.PodCount),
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

func (s *Service) GetInfrastructureNodeSummary(ctx context.Context, tenantID int64, startMs, endMs int64) (InfrastructureNodeSummary, error) {
	row, err := s.repo.QueryInfrastructureNodeSummary(ctx, tenantID, startMs, endMs)
	if err != nil {
		return InfrastructureNodeSummary{}, err
	}
	return InfrastructureNodeSummary{
		HealthyNodes:   int64(row.HealthyNodes),
		DegradedNodes:  int64(row.DegradedNodes),
		UnhealthyNodes: int64(row.UnhealthyNodes),
		TotalPods:      int64(row.TotalPods),
	}, nil
}

func (s *Service) GetInfrastructureNodeServices(ctx context.Context, tenantID int64, host string, startMs, endMs int64) ([]InfrastructureNodeService, error) {
	rows, err := s.repo.QueryInfrastructureNodeServices(ctx, tenantID, host, startMs, endMs)
	if err != nil {
		return nil, err
	}
	out := make([]InfrastructureNodeService, len(rows))
	for i, r := range rows {
		errorRate, avgLatency := metrics.REDDerivations(r.RequestCount, r.ErrorCount, r.DurationMsSum)
		out[i] = InfrastructureNodeService{
			ServiceName:  r.Service,
			RequestCount: int64(r.RequestCount),
			ErrorCount:   int64(r.ErrorCount),
			ErrorRate:    errorRate,
			AvgMs:        avgLatency,
			P95Ms:        r.P95LatencyMs,
			PodCount:     int64(r.PodCount),
		}
	}
	return out, nil
}
