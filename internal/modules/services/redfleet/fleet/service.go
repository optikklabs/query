package fleet

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/modules/services/redfleet/shared"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetFleetOverview(ctx context.Context, f shared.Filters) (FleetOverviewResponse, error) {
	rows, err := s.repo.GetFleetREDMetrics(ctx, f)
	if err != nil {
		return FleetOverviewResponse{}, err
	}
	services, err := mapFleetServices(rows)
	if err != nil {
		return FleetOverviewResponse{}, err
	}
	totals, err := computeFleetTotals(fleetTotalRow(rows), len(services), f.StartMs, f.EndMs)
	if err != nil {
		return FleetOverviewResponse{}, err
	}
	return FleetOverviewResponse{
		Totals:   totals,
		Services: services,
	}, nil
}

func (s *Service) GetRequestAndErrorRateTimeSeries(ctx context.Context, f shared.Filters) ([]ServicePerformancePoint, error) {
	rows, err := s.repo.GetRequestAndErrorRateTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()
	return timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r RequestRateRawRow) time.Time { return r.BucketAt },
		func(t time.Time, row RequestRateRawRow, ok bool) ServicePerformancePoint {
			pt := ServicePerformancePoint{TimestampMs: t.UnixMilli()}
			if ok {
				pt.RequestCount = row.RequestCount
				pt.ErrorCount = row.ErrorCount
				pt.RPS = float64(row.RequestCount) / grainSec
				pt.ErrorRate = metrics.Percentage(row.ErrorCount, row.RequestCount)
			}
			return pt
		}), nil
}

func (s *Service) GetRequestRateTimeSeries(ctx context.Context, f shared.Filters) (RequestRateSeries, error) {
	rows, err := s.repo.GetRequestRateTimeSeries(ctx, f)
	if err != nil {
		return RequestRateSeries{}, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()

	services, buckets, series := timebucket.FillGapsKeyed(f.StartMs, f.EndMs, grain, rows,
		func(r ServiceRequestRateRow) string { return r.Service },
		func(r ServiceRequestRateRow) time.Time { return r.BucketAt },
		func(_ time.Time, row ServiceRequestRateRow, _ bool) float64 {
			return float64(row.RequestCount) / grainSec
		})

	out := RequestRateSeries{
		TimestampsMs: make([]int64, len(buckets)),
		Series:       make([]RequestRateEntry, len(services)),
	}
	for i, t := range buckets {
		out.TimestampsMs[i] = t.UnixMilli()
	}
	for i, svc := range services {
		out.Series[i] = RequestRateEntry{ServiceName: svc, RPS: series[i]}
	}
	return out, nil
}

func (s *Service) GetStatusTimeSeries(ctx context.Context, f shared.Filters) ([]StatusTimeSeriesPoint, error) {
	rows, err := s.repo.GetStatusTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}
	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()

	return timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r StatusBucketRow) time.Time { return r.BucketAt },
		func(t time.Time, row StatusBucketRow, ok bool) StatusTimeSeriesPoint {
			pt := StatusTimeSeriesPoint{TimestampMs: t.UnixMilli()}
			if ok {
				pt.Status2xx = float64(row.Status2xx) / grainSec
				pt.Status4xx = float64(row.Status4xx) / grainSec
				pt.Status5xx = float64(row.Status5xx) / grainSec
				pt.StatusOther = float64(row.StatusOther) / grainSec
			}
			return pt
		}), nil
}

func (s *Service) GetLatencyPercentilesTimeSeries(ctx context.Context, f shared.Filters) ([]LatencyPercentilesPoint, error) {
	rows, err := s.repo.GetLatencyPercentilesTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	var firstErr error
	points := timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r LatencyPercentilesRow) time.Time { return r.BucketAt },
		func(t time.Time, row LatencyPercentilesRow, ok bool) LatencyPercentilesPoint {
			pt := LatencyPercentilesPoint{TimestampMs: t.UnixMilli()}
			if !ok || firstErr != nil {
				return pt
			}
			var err error
			if pt.P50Ms, err = shared.FinitePtr(row.P50Ms, "redfleet.latency.p50"); err != nil {
				firstErr = err
				return pt
			}
			if pt.P95Ms, err = shared.FinitePtr(row.P95Ms, "redfleet.latency.p95"); err != nil {
				firstErr = err
				return pt
			}
			if pt.P99Ms, err = shared.FinitePtr(row.P99Ms, "redfleet.latency.p99"); err != nil {
				firstErr = err
			}
			return pt
		})
	if firstErr != nil {
		return nil, firstErr
	}
	return points, nil
}

type serviceBucketTotal struct {
	BucketAt     time.Time
	RequestCount uint64
	ErrorCount   uint64
}

type endpointSeriesCell struct {
	rps     float64
	count   uint64
	errRate *float64
	p99     *float64
}

func (s *Service) GetREDByEndpointTimeSeries(ctx context.Context, f shared.Filters, limit int) (EndpointRateSeries, error) {
	rows, err := s.repo.GetREDByEndpointTimeSeries(ctx, f)
	if err != nil {
		return EndpointRateSeries{}, err
	}
	return buildEndpointRateSeries(rows, f, limit)
}

func buildEndpointRateSeries(rows []EndpointRateRow, f shared.Filters, limit int) (EndpointRateSeries, error) {
	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()
	var firstErr error
	onErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	operations, buckets, series := timebucket.FillGapsKeyed(f.StartMs, f.EndMs, grain, topEndpointRows(rows, limit),
		func(r EndpointRateRow) string { return r.OperationName },
		func(r EndpointRateRow) time.Time { return r.BucketAt },
		endpointCell(grainSec, onErr))
	if firstErr != nil {
		return EndpointRateSeries{}, firstErr
	}
	totals := timebucket.FillGaps(f.StartMs, f.EndMs, grain, serviceTotalRows(rows, grain),
		func(r serviceBucketTotal) time.Time { return r.BucketAt },
		totalCell(grainSec))
	return assembleEndpointRateSeries(operations, buckets, series, totals), nil
}

func serviceTotalRows(rows []EndpointRateRow, grain time.Duration) []serviceBucketTotal {
	byBucket := make(map[int64]*serviceBucketTotal, len(rows))
	for _, row := range rows {
		key := row.BucketAt.UTC().Truncate(grain).Unix()
		if byBucket[key] == nil {
			byBucket[key] = &serviceBucketTotal{BucketAt: row.BucketAt}
		}
		byBucket[key].RequestCount += row.RequestCount
		byBucket[key].ErrorCount += row.ErrorCount
	}
	totals := make([]serviceBucketTotal, 0, len(byBucket))
	for _, total := range byBucket {
		totals = append(totals, *total)
	}
	return totals
}

func endpointCell(grainSec float64, onErr func(error)) func(time.Time, EndpointRateRow, bool) endpointSeriesCell {
	return func(_ time.Time, row EndpointRateRow, ok bool) endpointSeriesCell {
		if !ok {
			return endpointSeriesCell{}
		}
		errRate := metrics.Percentage(row.ErrorCount, row.RequestCount)
		p99, err := spanstats.FiniteQuantile(row.QS, 0, row.RequestCount > 0, "redfleet.endpoint.p99")
		if err != nil {
			onErr(err)
			return endpointSeriesCell{}
		}
		return endpointSeriesCell{float64(row.RequestCount) / grainSec, row.RequestCount, errRate, p99}
	}
}

func totalCell(grainSec float64) func(time.Time, serviceBucketTotal, bool) endpointSeriesCell {
	return func(_ time.Time, row serviceBucketTotal, ok bool) endpointSeriesCell {
		if !ok {
			return endpointSeriesCell{}
		}
		return endpointSeriesCell{
			rps: float64(row.RequestCount) / grainSec, count: row.RequestCount,
			errRate: metrics.Percentage(row.ErrorCount, row.RequestCount),
		}
	}
}

func assembleEndpointRateSeries(operations []string, buckets []time.Time, series [][]endpointSeriesCell, totals []endpointSeriesCell) EndpointRateSeries {
	out := EndpointRateSeries{
		TimestampsMs: make([]int64, len(buckets)),
		Series:       make([]EndpointRateEntry, len(operations)),
		Totals: EndpointRateTotals{
			RPS:          make([]float64, len(buckets)),
			RequestCount: make([]uint64, len(buckets)),
			ErrorRate:    make([]*float64, len(buckets)),
		},
	}
	for i, bucket := range buckets {
		out.TimestampsMs[i] = bucket.UnixMilli()
	}
	for i, c := range totals {
		out.Totals.RPS[i], out.Totals.RequestCount[i], out.Totals.ErrorRate[i] = c.rps, c.count, c.errRate
	}
	for i, operation := range operations {
		entry := EndpointRateEntry{
			OperationName: operation,
			RPS:           make([]float64, len(buckets)),
			RequestCount:  make([]uint64, len(buckets)),
			ErrorRate:     make([]*float64, len(buckets)),
			P99Ms:         make([]*float64, len(buckets)),
		}
		for j, c := range series[i] {
			entry.RPS[j], entry.RequestCount[j] = c.rps, c.count
			entry.ErrorRate[j], entry.P99Ms[j] = c.errRate, c.p99
		}
		out.Series[i] = entry
	}
	slices.SortStableFunc(out.Series, func(a, b EndpointRateEntry) int {
		return cmp.Or(cmp.Compare(seriesLoad(b.RPS), seriesLoad(a.RPS)), strings.Compare(a.OperationName, b.OperationName))
	})
	return out
}

func topEndpointRows(rows []EndpointRateRow, limit int) []EndpointRateRow {
	volume := make(map[string]uint64)
	for _, row := range rows {
		if row.OperationName != "" {
			volume[row.OperationName] += row.RequestCount
		}
	}
	names := make([]string, 0, len(volume))
	for name := range volume {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(volume[b], volume[a]), strings.Compare(a, b))
	})
	if len(names) > limit {
		names = names[:limit]
	}

	keep := make(map[string]struct{}, len(names))
	for _, name := range names {
		keep[name] = struct{}{}
	}
	out := make([]EndpointRateRow, 0, len(rows))
	for _, row := range rows {
		if _, ok := keep[row.OperationName]; ok {
			out = append(out, row)
		}
	}
	return out
}

func seriesLoad(rps []float64) float64 {
	var total float64
	for _, v := range rps {
		total += v
	}
	return total
}

func mapFleetServices(rows []REDMetricsRow) ([]ServiceREDMetric, error) {
	services := make([]ServiceREDMetric, 0, len(rows))
	for _, row := range rows {
		if row.IsTotal != 0 {
			continue
		}
		var p50, p95, p99 *float64
		if row.TotalCount > 0 {
			var err error
			if p50, err = shared.FinitePtr(row.P50Ms, "redfleet.services.p50"); err != nil {
				return nil, err
			}
			if p95, err = shared.FinitePtr(row.P95Ms, "redfleet.services.p95"); err != nil {
				return nil, err
			}
			if p99, err = shared.FinitePtr(row.P99Ms, "redfleet.services.p99"); err != nil {
				return nil, err
			}
		}
		services = append(services, ServiceREDMetric{
			ServiceName:  row.Service,
			RequestCount: int64(row.TotalCount),
			ErrorCount:   int64(row.ErrorCount),
			P50Ms:        p50,
			P95Ms:        p95,
			P99Ms:        p99,
			Version:      row.Version,
			Environment:  row.Environment,
			Instances:    row.Instances,
		})
	}
	return services, nil
}

func fleetTotalRow(rows []REDMetricsRow) *REDMetricsRow {
	for i := range rows {
		if rows[i].IsTotal != 0 {
			return &rows[i]
		}
	}
	return nil
}

func computeFleetTotals(total *REDMetricsRow, serviceCount int, startMs, endMs int64) (FleetTotals, error) {
	durationSec, err := shared.WindowSeconds(shared.Filters{StartMs: startMs, EndMs: endMs})
	if err != nil {
		return FleetTotals{}, err
	}
	if total == nil {
		return FleetTotals{ServiceCount: int64(serviceCount)}, nil
	}
	totalCount := int64(total.TotalCount)
	totalErrors := int64(total.ErrorCount)
	totalRPS, err := spanstats.FiniteFloat(float64(totalCount)/durationSec, "redfleet.totals.rps")
	if err != nil {
		return FleetTotals{}, err
	}
	var p50, p95, p99 *float64
	if totalCount > 0 {
		if p50, err = shared.FinitePtr(total.P50Ms, "redfleet.totals.p50"); err != nil {
			return FleetTotals{}, err
		}
		if p95, err = shared.FinitePtr(total.P95Ms, "redfleet.totals.p95"); err != nil {
			return FleetTotals{}, err
		}
		if p99, err = shared.FinitePtr(total.P99Ms, "redfleet.totals.p99"); err != nil {
			return FleetTotals{}, err
		}
	}
	return FleetTotals{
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
