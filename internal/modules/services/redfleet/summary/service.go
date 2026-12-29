package summary

import (
	"context"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/modules/services/redfleet/fleet"
	"github.com/optikklabs/query/internal/modules/services/redfleet/shared"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Service struct {
	repo      *Repository
	fleetRepo *fleet.Repository
}

func NewService(repo *Repository, fleetRepo *fleet.Repository) *Service {
	return &Service{repo: repo, fleetRepo: fleetRepo}
}

var summaryMetrics = []string{
	infraconsts.MetricSystemCPUUtilization,
	infraconsts.MetricSystemCPUUsage,
	infraconsts.MetricProcessCPUUsage,
	infraconsts.MetricJVMCPUUtilization,
	infraconsts.MetricSystemMemoryUtilization,
	infraconsts.MetricSystemDiskUtilization,
}

var saturationSeriesMetrics = []string{
	infraconsts.MetricSystemCPUUtilization,
	infraconsts.MetricSystemCPUUsage,
	infraconsts.MetricProcessCPUUsage,
	infraconsts.MetricJVMCPUUtilization,
}

func (s *Service) GetServiceSummary(ctx context.Context, f shared.Filters) (ServiceSummaryResponse, error) {
	serviceName := f.SingleService()

	var (
		redRows []fleet.REDMetricsRow
		sats    []ServiceMetricRow
	)
	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		redRows, err = s.fleetRepo.GetFleetREDMetrics(groupCtx, f)
		return err
	})
	g.Go(func() error {
		var err error
		sats, err = s.repo.GetServiceSaturationAggs(groupCtx, f.TenantID, f.StartMs, f.EndMs, serviceName, summaryMetrics)
		return err
	})
	if err := g.Wait(); err != nil {
		return ServiceSummaryResponse{}, err
	}

	resp := ServiceSummaryResponse{ServiceName: serviceName}
	resp.CPUUtilization, resp.MemoryUtilization, resp.DiskUtilization = extractSaturationAverages(sats)
	if len(redRows) > 0 {
		durationSec, err := shared.WindowSeconds(f)
		if err != nil {
			return ServiceSummaryResponse{}, err
		}
		row := redRows[0]
		resp.RequestCount = int64(row.TotalCount)
		resp.ErrorCount = int64(row.ErrorCount)
		resp.RPS = float64(resp.RequestCount) / durationSec
		resp.ErrorRate = metrics.Percentage(resp.ErrorCount, resp.RequestCount)
		if resp.RequestCount > 0 {
			if resp.P50Ms, err = shared.FinitePtr(row.P50Ms, "redfleet.summary.p50"); err != nil {
				return ServiceSummaryResponse{}, err
			}
			if resp.P95Ms, err = shared.FinitePtr(row.P95Ms, "redfleet.summary.p95"); err != nil {
				return ServiceSummaryResponse{}, err
			}
			if resp.P99Ms, err = shared.FinitePtr(row.P99Ms, "redfleet.summary.p99"); err != nil {
				return ServiceSummaryResponse{}, err
			}
		}
	}
	return resp, nil
}

func (s *Service) GetServiceSaturationTimeSeries(ctx context.Context, f shared.Filters) ([]SaturationTimeSeriesPoint, error) {
	rows, err := s.repo.GetServiceSaturationTimeSeries(ctx, f.TenantID, f.StartMs, f.EndMs, f.SingleService(), saturationSeriesMetrics)
	if err != nil {
		return nil, err
	}
	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	byBucket := make(map[int64][]float64)
	for _, row := range rows {
		if row.Value == nil {
			continue
		}
		key := row.BucketAt.UTC().Truncate(grain).Unix()
		byBucket[key] = append(byBucket[key], infraconsts.RatioPct(*row.Value))
	}
	buckets := timebucket.DenseBuckets(f.StartMs, f.EndMs, grain)
	out := make([]SaturationTimeSeriesPoint, len(buckets))
	for i, t := range buckets {
		out[i] = SaturationTimeSeriesPoint{TimestampMs: t.UnixMilli(), Value: infraconsts.Mean(byBucket[t.Unix()])}
	}
	return out, nil
}

func extractSaturationAverages(sats []ServiceMetricRow) (cpu, mem, disk *float64) {
	var cpuValues []float64
	for _, row := range sats {
		if row.Value == nil {
			continue
		}
		pct := infraconsts.RatioPct(*row.Value)
		switch row.MetricName {
		case infraconsts.MetricSystemCPUUtilization, infraconsts.MetricSystemCPUUsage, infraconsts.MetricProcessCPUUsage, infraconsts.MetricJVMCPUUtilization:
			cpuValues = append(cpuValues, pct)
		case infraconsts.MetricSystemMemoryUtilization:
			mem = new(pct)
		case infraconsts.MetricSystemDiskUtilization:
			disk = new(pct)
		}
	}
	return infraconsts.Mean(cpuValues), mem, disk
}
