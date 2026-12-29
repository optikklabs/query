package containerdetail

import (
	"context"

	"github.com/optikklabs/query/internal/modules/infrastructure/shared"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesdefs"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetAvgCPU(ctx context.Context, tenantID int64, startMs, endMs int64) (MetricValue, error) {
	byMetric, err := s.repo.QueryMetricAverages(ctx, tenantID, startMs, endMs, infraconsts.CPUMetrics)
	if err != nil {
		return MetricValue{}, err
	}
	return MetricValue{Value: shared.FoldCPU(byMetric)}, nil
}

func (s *Service) GetAvgMemory(ctx context.Context, tenantID int64, startMs, endMs int64) (MetricValue, error) {
	byMetric, err := s.repo.QueryMetricAverages(ctx, tenantID, startMs, endMs, infraconsts.MemoryMetrics)
	if err != nil {
		return MetricValue{}, err
	}
	return MetricValue{Value: shared.FoldMem(byMetric)}, nil
}

func (s *Service) GetPodSeries(ctx context.Context, tenantID int64, pod, metricID string, startMs, endMs int64) ([]SeriesPoint, error) {
	def, ok := seriesdefs.Pod.Def(metricID)
	if !ok {
		return nil, shared.ErrUnknownMetricGroup
	}
	rows, err := s.repo.QueryPodSeries(ctx, tenantID, pod, startMs, endMs, def)
	if err != nil {
		return nil, err
	}
	return shared.ScaleSeries(rows, def), nil
}

func (s *Service) GetPodOverview(ctx context.Context, tenantID int64, pod string, startMs, endMs int64) (PodOverview, error) {
	meta, err := s.repo.QueryPodMeta(ctx, tenantID, pod, startMs, endMs)
	if err != nil {
		return PodOverview{}, err
	}
	red, err := s.repo.QueryPodRED(ctx, tenantID, pod, startMs, endMs)
	if err != nil {
		return PodOverview{}, err
	}

	out := PodOverview{
		Pod:              pod,
		Host:             meta.Host,
		LastSeenMs:       nullable.TimePtrMs(meta.LastSeen),
		Containers:       nullable.OrEmpty(meta.Containers),
		Services:         nullable.OrEmpty(meta.Services),
		Environments:     nullable.OrEmpty(meta.Environments),
		Namespaces:       nullable.OrEmpty(meta.Namespaces),
		AvailableMetrics: nullable.OrEmpty(seriesdefs.Pod.GroupsFor(meta.MetricNames)),
		RequestCount:     int64(red.RequestCount),
		ErrorCount:       int64(red.ErrorCount),
	}
	if red.RequestCount > 0 {
		out.ErrorRate = metrics.Percentage(red.ErrorCount, red.RequestCount)
		out.AvgMs = new(red.DurationMsSum / float64(red.RequestCount))
		out.P95Ms = new(red.P95LatencyMs)
	}
	return out, nil
}
