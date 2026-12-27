package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/modules/services/redfleet/filter"
	"github.com/optikklabs/query/internal/modules/services/redfleet/models"
	"github.com/optikklabs/query/internal/modules/services/redfleet/repository"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Service struct {
	repo *repository.Repository
}

func NewService(repo *repository.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetFleetOverview(ctx context.Context, f filter.Filters) (models.FleetOverviewResponse, error) {
	rows, err := s.repo.GetFleetREDMetrics(ctx, f)
	if err != nil {
		return models.FleetOverviewResponse{}, err
	}
	services, err := mapFleetServices(rows)
	if err != nil {
		return models.FleetOverviewResponse{}, err
	}
	totals, err := computeFleetTotals(fleetTotalRow(rows), len(services), f.StartMs, f.EndMs)
	if err != nil {
		return models.FleetOverviewResponse{}, err
	}
	return models.FleetOverviewResponse{
		Totals:   totals,
		Services: services,
	}, nil
}

func (s *Service) GetRequestAndErrorRateTimeSeries(ctx context.Context, f filter.Filters) ([]models.ServicePerformancePoint, error) {
	rows, err := s.repo.GetRequestAndErrorRateTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()
	return timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r models.RequestRateRawRow) time.Time { return r.BucketAt },
		func(t time.Time, row models.RequestRateRawRow, ok bool) models.ServicePerformancePoint {
			pt := models.ServicePerformancePoint{TimestampMs: t.UnixMilli()}
			if ok {
				pt.RequestCount = row.RequestCount
				pt.ErrorCount = row.ErrorCount
				pt.RPS = float64(row.RequestCount) / grainSec
				pt.ErrorRate = metrics.Percentage(row.ErrorCount, row.RequestCount)
			}
			return pt
		}), nil
}

func (s *Service) GetRequestRateTimeSeries(ctx context.Context, f filter.Filters) (models.RequestRateSeries, error) {
	rows, err := s.repo.GetRequestRateTimeSeries(ctx, f)
	if err != nil {
		return models.RequestRateSeries{}, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()

	services, buckets, series := timebucket.FillGapsKeyed(f.StartMs, f.EndMs, grain, rows,
		func(r models.ServiceRequestRateRow) string { return r.Service },
		func(r models.ServiceRequestRateRow) time.Time { return r.BucketAt },
		func(_ time.Time, row models.ServiceRequestRateRow, _ bool) float64 {
			return float64(row.RequestCount) / grainSec
		})

	out := models.RequestRateSeries{
		TimestampsMs: make([]int64, len(buckets)),
		Series:       make([]models.RequestRateEntry, len(services)),
	}
	for i, t := range buckets {
		out.TimestampsMs[i] = t.UnixMilli()
	}
	for i, svc := range services {
		out.Series[i] = models.RequestRateEntry{ServiceName: svc, RPS: series[i]}
	}
	return out, nil
}

func (s *Service) GetStatusTimeSeries(ctx context.Context, f filter.Filters) ([]models.StatusTimeSeriesPoint, error) {
	rows, err := s.repo.GetStatusTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}
	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()

	return timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r models.StatusBucketRow) time.Time { return r.BucketAt },
		func(t time.Time, row models.StatusBucketRow, ok bool) models.StatusTimeSeriesPoint {
			pt := models.StatusTimeSeriesPoint{TimestampMs: t.UnixMilli()}
			if ok {
				pt.Status2xx = float64(row.Status2xx) / grainSec
				pt.Status4xx = float64(row.Status4xx) / grainSec
				pt.Status5xx = float64(row.Status5xx) / grainSec
				pt.StatusOther = float64(row.StatusOther) / grainSec
			}
			return pt
		}), nil
}

func (s *Service) GetLatencyPercentilesTimeSeries(ctx context.Context, f filter.Filters) ([]models.LatencyPercentilesPoint, error) {
	rows, err := s.repo.GetLatencyPercentilesTimeSeries(ctx, f)
	if err != nil {
		return nil, err
	}

	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	var firstErr error
	points := timebucket.FillGaps(f.StartMs, f.EndMs, grain, rows,
		func(r models.LatencyPercentilesRow) time.Time { return r.BucketAt },
		func(t time.Time, row models.LatencyPercentilesRow, ok bool) models.LatencyPercentilesPoint {
			pt := models.LatencyPercentilesPoint{TimestampMs: t.UnixMilli()}
			if !ok || firstErr != nil {
				return pt
			}
			var err error
			if pt.P50Ms, err = finitePtr(row.P50Ms, "redfleet.latency.p50"); err != nil {
				firstErr = err
				return pt
			}
			if pt.P95Ms, err = finitePtr(row.P95Ms, "redfleet.latency.p95"); err != nil {
				firstErr = err
				return pt
			}
			if pt.P99Ms, err = finitePtr(row.P99Ms, "redfleet.latency.p99"); err != nil {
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

func (s *Service) GetREDByEndpointTimeSeries(ctx context.Context, f filter.Filters, limit int) (models.EndpointRateSeries, error) {
	rows, err := s.repo.GetREDByEndpointTimeSeries(ctx, f)
	if err != nil {
		return models.EndpointRateSeries{}, err
	}
	return buildEndpointRateSeries(rows, f, limit)
}

func buildEndpointRateSeries(rows []models.EndpointRateRow, f filter.Filters, limit int) (models.EndpointRateSeries, error) {
	grain := timebucket.DisplayGrain(f.EndMs - f.StartMs)
	grainSec := grain.Seconds()
	var firstErr error
	onErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	operations, buckets, series := timebucket.FillGapsKeyed(f.StartMs, f.EndMs, grain, topEndpointRows(rows, limit),
		func(r models.EndpointRateRow) string { return r.OperationName },
		func(r models.EndpointRateRow) time.Time { return r.BucketAt },
		endpointCell(grainSec, onErr))
	if firstErr != nil {
		return models.EndpointRateSeries{}, firstErr
	}
	totals := timebucket.FillGaps(f.StartMs, f.EndMs, grain, serviceTotalRows(rows, grain),
		func(r serviceBucketTotal) time.Time { return r.BucketAt },
		totalCell(grainSec))
	return assembleEndpointRateSeries(operations, buckets, series, totals), nil
}

func serviceTotalRows(rows []models.EndpointRateRow, grain time.Duration) []serviceBucketTotal {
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

func endpointCell(grainSec float64, onErr func(error)) func(time.Time, models.EndpointRateRow, bool) endpointSeriesCell {
	return func(_ time.Time, row models.EndpointRateRow, ok bool) endpointSeriesCell {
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

func assembleEndpointRateSeries(operations []string, buckets []time.Time, series [][]endpointSeriesCell, totals []endpointSeriesCell) models.EndpointRateSeries {
	out := models.EndpointRateSeries{
		TimestampsMs: make([]int64, len(buckets)),
		Series:       make([]models.EndpointRateEntry, len(operations)),
		Totals: models.EndpointRateTotals{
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
		entry := models.EndpointRateEntry{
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
	slices.SortStableFunc(out.Series, func(a, b models.EndpointRateEntry) int {
		return cmp.Or(cmp.Compare(seriesLoad(b.RPS), seriesLoad(a.RPS)), strings.Compare(a.OperationName, b.OperationName))
	})
	return out
}

func topEndpointRows(rows []models.EndpointRateRow, limit int) []models.EndpointRateRow {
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
	out := make([]models.EndpointRateRow, 0, len(rows))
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
