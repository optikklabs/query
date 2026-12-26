package service

import (
	"github.com/optikklabs/query/internal/modules/services/redfleet/filter"
	"github.com/optikklabs/query/internal/modules/services/redfleet/models"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

func windowSeconds(f filter.Filters) (float64, error) {
	if f.EndMs <= f.StartMs {
		return 0, errorcode.ValidationError{Msg: "time window must be positive"}
	}
	return float64(f.EndMs-f.StartMs) / 1000.0, nil
}

func finitePtr(v float64, label string) (*float64, error) {
	f, err := spanstats.FiniteFloat(v, label)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func mapFleetServices(rows []models.REDMetricsRow) ([]models.ServiceREDMetric, error) {
	services := make([]models.ServiceREDMetric, 0, len(rows))
	for _, row := range rows {
		if row.IsTotal != 0 {
			continue
		}
		var p50, p95, p99 *float64
		if row.TotalCount > 0 {
			var err error
			if p50, err = finitePtr(row.P50Ms, "redfleet.services.p50"); err != nil {
				return nil, err
			}
			if p95, err = finitePtr(row.P95Ms, "redfleet.services.p95"); err != nil {
				return nil, err
			}
			if p99, err = finitePtr(row.P99Ms, "redfleet.services.p99"); err != nil {
				return nil, err
			}
		}
		services = append(services, models.ServiceREDMetric{
			ServiceName:  row.ServiceName,
			RequestCount: int64(row.TotalCount),
			ErrorCount:   int64(row.ErrorCount),
			P50Latency:   p50,
			P95Latency:   p95,
			P99Latency:   p99,
			Version:      row.Version,
			Environment:  row.Environment,
			Instances:    row.Instances,
		})
	}
	return services, nil
}

func fleetTotalRow(rows []models.REDMetricsRow) *models.REDMetricsRow {
	for i := range rows {
		if rows[i].IsTotal != 0 {
			return &rows[i]
		}
	}
	return nil
}

func computeFleetTotals(total *models.REDMetricsRow, serviceCount int, startMs, endMs int64) (models.FleetTotals, error) {
	durationSec, err := windowSeconds(filter.Filters{StartMs: startMs, EndMs: endMs})
	if err != nil {
		return models.FleetTotals{}, err
	}

	if total == nil {
		return models.FleetTotals{ServiceCount: int64(serviceCount)}, nil
	}
	totalCount := int64(total.TotalCount)
	totalErrors := int64(total.ErrorCount)
	totalRPS, err := spanstats.FiniteFloat(float64(totalCount)/durationSec, "redfleet.totals.rps")
	if err != nil {
		return models.FleetTotals{}, err
	}
	var p50, p95, p99 *float64
	if totalCount > 0 {
		if p50, err = finitePtr(total.P50Ms, "redfleet.totals.p50"); err != nil {
			return models.FleetTotals{}, err
		}
		if p95, err = finitePtr(total.P95Ms, "redfleet.totals.p95"); err != nil {
			return models.FleetTotals{}, err
		}
		if p99, err = finitePtr(total.P99Ms, "redfleet.totals.p99"); err != nil {
			return models.FleetTotals{}, err
		}
	}
	return models.FleetTotals{
		ServiceCount:   int64(serviceCount),
		TotalSpanCount: totalCount,
		TotalErrors:    totalErrors,
		TotalRPS:       totalRPS,
		AvgErrorRate:   metrics.Percentage(totalErrors, totalCount),
		AvgP50Ms:       p50,
		AvgP95Ms:       p95,
		AvgP99Ms:       p99,
	}, nil
}

func toTopDBQuery(row models.TopDBQueryRow, durationSec float64) (models.TopDBQuery, error) {
	red, err := redMetrics(row.TotalCount, row.ErrorCount, row.P50Ms, row.P95Ms, row.P99Ms, durationSec)
	if err != nil {
		return models.TopDBQuery{}, err
	}
	return models.TopDBQuery{
		OperationName: row.OperationName,
		ServiceName:   row.ServiceName,
		DBSystem:      row.DBSystem,
		REDMetrics:    red,
	}, nil
}

func toTopEndpoint(row models.TopEndpointRow, durationSec float64) (models.TopEndpoint, error) {
	red, err := redMetrics(row.TotalCount, row.ErrorCount, row.P50Ms, row.P95Ms, row.P99Ms, durationSec)
	if err != nil {
		return models.TopEndpoint{}, err
	}
	return models.TopEndpoint{
		OperationName: row.OperationName,
		ServiceName:   row.ServiceName,
		SpanKind:      row.SpanKind,
		HTTPRoute:     row.HTTPRoute,
		HTTPMethod:    row.HTTPMethod,
		RPCSystem:     row.RPCSystem,
		REDMetrics:    red,
	}, nil
}

func redMetrics(total, errors uint64, p50Raw, p95Raw, p99Raw, durationSec float64) (models.REDMetrics, error) {
	var p50, p95, p99 *float64
	if total > 0 {
		var err error
		if p50, err = finitePtr(p50Raw, "redfleet.p50"); err != nil {
			return models.REDMetrics{}, err
		}
		if p95, err = finitePtr(p95Raw, "redfleet.p95"); err != nil {
			return models.REDMetrics{}, err
		}
		if p99, err = finitePtr(p99Raw, "redfleet.p99"); err != nil {
			return models.REDMetrics{}, err
		}
	}
	return models.REDMetrics{
		RPS: float64(total) / durationSec, ErrorRate: metrics.Percentage(errors, total),
		ErrorCount: int64(errors), TotalCount: int64(total),
		P50Ms: p50, P95Ms: p95, P99Ms: p99,
	}, nil
}

// extractSaturationAverages folds the summary's usage ratios into
// percentages: CPU is the mean of the CPU metrics reported.
func extractSaturationAverages(sats []models.ServiceMetricRow) (cpu, mem, disk *float64) {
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
