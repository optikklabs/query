package core

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/metrics"
)

const (
	topServiceSeries = 5
	topServiceRows   = 12
)

type Service struct {
	repo *Repository
	cfg  Config
}

func NewService(repo *Repository, cfg Config) *Service { return &Service{repo: repo, cfg: cfg} }

const dateLayout = time.DateOnly

// dateAxis is the list of UTC days a report covers, with each day's index.
type dateAxis struct {
	dates []string
	index map[string]int
}

func newDateAxis(startMs, endMs int64) dateAxis {
	day := time.UnixMilli(startMs).UTC().Truncate(24 * time.Hour)
	last := time.UnixMilli(endMs - 1).UTC().Truncate(24 * time.Hour)
	axis := dateAxis{index: map[string]int{}}
	for ; !day.After(last); day = day.AddDate(0, 0, 1) {
		axis.index[day.Format(dateLayout)] = len(axis.dates)
		axis.dates = append(axis.dates, day.Format(dateLayout))
	}
	return axis
}

// position returns t's index on the axis.
func (a dateAxis) position(t time.Time) (int, bool) {
	i, ok := a.index[t.UTC().Format(dateLayout)]
	return i, ok
}

// fill sums rows into per-day count and byte series aligned to the axis.
func (a dateAxis) fill(rows []dateCountRow) (counts, bytes []uint64) {
	counts = make([]uint64, len(a.dates))
	bytes = make([]uint64, len(a.dates))
	for _, row := range rows {
		if i, ok := a.position(row.Day); ok {
			counts[i] += row.Count
			bytes[i] += row.Bytes
		}
	}
	return counts, bytes
}

func sum(values []uint64) uint64 {
	var t uint64
	for _, v := range values {
		t += v
	}
	return t
}

func daysInMonth(t time.Time) int {
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

type alignedSignals struct {
	logsC, logsB       []uint64
	spansC, spansB     []uint64
	metricsC, metricsB []uint64
}

func (s *Service) summaryFromUsage(
	axis dateAxis,
	aligned alignedSignals,
	activeTS uint64,
	topMetric nameCountRow,
	endMs int64,
) SummaryResponse {
	logsTotal, spansTotal, metricsTotal := sum(aligned.logsC), sum(aligned.spansC), sum(aligned.metricsC)
	logsBytes, spansBytes, metricsBytes := sum(aligned.logsB), sum(aligned.spansB), sum(aligned.metricsB)
	records := logsTotal + spansTotal + metricsTotal
	bytesTotal := logsBytes + spansBytes + metricsBytes

	peak := PeakDay{}
	for i, d := range axis.dates {
		dayRecords := aligned.logsC[i] + aligned.spansC[i] + aligned.metricsC[i]
		dayBytes := aligned.logsB[i] + aligned.spansB[i] + aligned.metricsB[i]
		if dayRecords >= peak.Records {
			peak = PeakDay{Date: d, Records: dayRecords, Bytes: dayBytes}
		}
	}

	end := time.UnixMilli(endMs - 1).UTC()
	daysElapsed := end.Day()
	totalDays := daysInMonth(end)
	windowDays := uint64(max(1, len(axis.dates)))
	dailyAvg := records / windowDays
	dailyAvgBytes := bytesTotal / windowDays
	recCommit := s.cfg.MonthlyRecordCommitment
	byteCommit := s.cfg.MonthlyByteCommitment
	return SummaryResponse{
		Totals: SignalTotals{
			Logs: logsTotal, Spans: spansTotal, MetricDatapoints: metricsTotal, Records: records,
			LogsBytes: logsBytes, SpansBytes: spansBytes, MetricBytes: metricsBytes, Bytes: bytesTotal,
		},
		ActiveTimeseries:       activeTS,
		TopCardinalityMetric:   TopMetric{Name: topMetric.Name, Timeseries: topMetric.Count},
		DailyAverage:           dailyAvg,
		DailyAverageBytes:      dailyAvgBytes,
		Peak:                   peak,
		DaysElapsed:            daysElapsed,
		DaysInMonth:            totalDays,
		CommitmentRecords:      recCommit,
		CommitmentBytes:        byteCommit,
		CommitmentUsedPct:      metrics.Percentage(records, recCommit),
		CommitmentUsedBytesPct: metrics.Percentage(bytesTotal, byteCommit),
		ByType: []TypeShare{
			{Type: "logs", Label: "Logs", Records: logsTotal, Pct: metrics.Percentage(logsTotal, records), Bytes: logsBytes, BytesPct: metrics.Percentage(logsBytes, bytesTotal)},
			{Type: "spans", Label: "Spans (APM)", Records: spansTotal, Pct: metrics.Percentage(spansTotal, records), Bytes: spansBytes, BytesPct: metrics.Percentage(spansBytes, bytesTotal)},
			{Type: "metrics", Label: "Custom metrics", Records: metricsTotal, Pct: metrics.Percentage(metricsTotal, records), Bytes: metricsBytes, BytesPct: metrics.Percentage(metricsBytes, bytesTotal)},
		},
	}
}

func (s *Service) costFromUsage(aligned alignedSignals, endMs int64) CostResponse {
	end := time.UnixMilli(endMs - 1).UTC()
	u := usageQuantities{
		logsBytes:     sum(aligned.logsB),
		spansBytes:    sum(aligned.spansB),
		metricSamples: sum(aligned.metricsC),
		daysElapsed:   end.Day(),
		daysInMonth:   daysInMonth(end),
	}
	return estimateCost(u, s.cfg.Rates())
}

func (s *Service) Verify(ctx context.Context, tenant, start, end int64) (SignalCounts, error) {
	if start < time.Now().Add(-48*time.Hour-time.Minute).UnixMilli() {
		return SignalCounts{}, errorcode.ValidationError{Msg: "verification requires data within the last 48 hours"}
	}
	return s.repo.Verify(ctx, tenant, start, end)
}

func (s *Service) Overview(ctx context.Context, tenantID, startMs, endMs int64) (OverviewResponse, error) {
	const hourMs = int64(time.Hour / time.Millisecond)
	receiptStartMs := startMs - startMs%hourMs
	receiptEndMs := (endMs + hourMs - 1) / hourMs * hourMs
	priorStartMs := receiptStartMs - (receiptEndMs - receiptStartMs)
	var (
		daily       []signalDateCountRow
		serviceRows []serviceUsageRow
		series      []svcCountRow
		cardinality []metricCardinalityRow
	)

	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		daily, err = s.repo.DailySignals(groupCtx, tenantID, receiptStartMs, receiptEndMs)
		return wrapOverviewError("daily usage", err)
	})
	g.Go(func() error {
		var err error

		serviceRows, err = s.repo.ServiceUsage(
			groupCtx, tenantID, priorStartMs, receiptStartMs, receiptEndMs,
		)
		return wrapOverviewError("service usage", err)
	})
	g.Go(func() error {
		var err error
		series, err = s.repo.ServiceTimeseries(groupCtx, tenantID, startMs, endMs)
		return wrapOverviewError("service timeseries", err)
	})
	g.Go(func() error {
		var err error
		cardinality, err = s.repo.MetricCardinality(groupCtx, tenantID, startMs, endMs)
		return wrapOverviewError("metric cardinality", err)
	})
	if err := g.Wait(); err != nil {
		return OverviewResponse{}, err
	}

	logs, spans, metricRows := splitDailySignals(daily)
	usage := splitServiceUsage(serviceRows)
	active, top := summarizeCardinality(cardinality)
	axis := newDateAxis(startMs, endMs)
	logsC, logsB := axis.fill(logs)
	spansC, spansB := axis.fill(spans)
	metricsC, metricsB := axis.fill(metricRows)
	aligned := alignedSignals{
		logsC: logsC, logsB: logsB,
		spansC: spansC, spansB: spansB,
		metricsC: metricsC, metricsB: metricsB,
	}

	return OverviewResponse{
		ReceiptStartMs: receiptStartMs, ReceiptEndMs: receiptEndMs, PriorReceiptStartMs: priorStartMs,
		Summary:             s.summaryFromUsage(axis, aligned, active, top, endMs),
		Cost:                s.costFromUsage(aligned, endMs),
		TimeseriesByType:    timeseriesByType(axis, aligned),
		TimeseriesByService: timeseriesByServiceRows(axis, usage.dailyLogs, usage.dailySpans),
		Services:            servicesFromUsage(axis, usage, series),
	}, nil
}

func wrapOverviewError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("ingestion.Overview %s: %w", operation, err)
}

func splitDailySignals(rows []signalDateCountRow) (logs, spans, metricRows []dateCountRow) {
	for _, row := range rows {
		value := dateCountRow{Day: row.Day, Count: row.Count, Bytes: row.Bytes}
		switch row.Signal {
		case "logs":
			logs = append(logs, value)
		case "spans":
			spans = append(spans, value)
		case "metrics":
			metricRows = append(metricRows, value)
		}
	}
	return logs, spans, metricRows
}

type serviceUsageSets struct {
	logTotals, spanTotals []svcCountRow
	priorLogs, priorSpans []svcCountRow
	dailyLogs, dailySpans []svcDateCountRow
}

func splitServiceUsage(rows []serviceUsageRow) serviceUsageSets {
	currentLogs := make(map[string]*svcCountRow)
	currentSpans := make(map[string]*svcCountRow)
	previousLogs := make(map[string]*svcCountRow)
	previousSpans := make(map[string]*svcCountRow)
	var out serviceUsageSets

	for _, row := range rows {
		current := row.Period == "current"
		if current {
			daily := svcDateCountRow{
				Day: row.Day, Service: row.Service,
				Count: row.Count, Bytes: row.Bytes,
			}
			switch row.Signal {
			case "logs":
				out.dailyLogs = append(out.dailyLogs, daily)
			case "spans":
				out.dailySpans = append(out.dailySpans, daily)
			}
		}

		var target map[string]*svcCountRow
		switch row.Signal {
		case "logs":
			target = previousLogs
			if current {
				target = currentLogs
			}
		case "spans":
			target = previousSpans
			if current {
				target = currentSpans
			}
		default:
			continue
		}
		value := target[row.Service]
		if value == nil {
			value = &svcCountRow{Service: row.Service, Env: row.Env}
			target[row.Service] = value
		}
		value.Count += row.Count
		value.Bytes += row.Bytes
		if value.Env == "" {
			value.Env = row.Env
		}
	}

	for _, pair := range []struct {
		dst *[]svcCountRow
		src map[string]*svcCountRow
	}{{&out.logTotals, currentLogs}, {&out.spanTotals, currentSpans}, {&out.priorLogs, previousLogs}, {&out.priorSpans, previousSpans}} {
		*pair.dst = make([]svcCountRow, 0, len(pair.src))
		for _, v := range pair.src {
			*pair.dst = append(*pair.dst, *v)
		}
	}
	return out
}

func summarizeCardinality(rows []metricCardinalityRow) (uint64, nameCountRow) {
	var active uint64
	var top nameCountRow
	for _, row := range rows {
		if row.IsTotal != 0 {
			active = row.Count
			continue
		}
		if row.Count > top.Count {
			top = nameCountRow{Name: row.Name, Count: row.Count}
		}
	}
	return active, top
}

type serviceAgg struct {
	env        string
	logs       uint64
	spans      uint64
	timeseries uint64
	logsBytes  uint64
	spansBytes uint64
}

func (a *serviceAgg) records() uint64 { return a.logs + a.spans }
func (a *serviceAgg) bytes() uint64   { return a.logsBytes + a.spansBytes }

func aggregateServices(logTotals, spanTotals, tsTotals []svcCountRow) map[string]*serviceAgg {
	services := map[string]*serviceAgg{}
	get := func(name string) *serviceAgg {
		a := services[name]
		if a == nil {
			a = &serviceAgg{}
			services[name] = a
		}
		return a
	}
	for _, row := range logTotals {
		a := get(row.Service)
		a.logs, a.logsBytes, a.env = row.Count, row.Bytes, row.Env
	}
	for _, row := range spanTotals {
		a := get(row.Service)
		a.spans, a.spansBytes = row.Count, row.Bytes
		if a.env == "" {
			a.env = row.Env
		}
	}
	for _, row := range tsTotals {
		a := get(row.Service)
		a.timeseries = row.Count
		if a.env == "" {
			a.env = row.Env
		}
	}
	return services
}

func priorRecordTotals(priorLogs, priorSpans []svcCountRow) map[string]uint64 {
	totals := map[string]uint64{}
	for _, row := range priorLogs {
		totals[row.Service] += row.Count
	}
	for _, row := range priorSpans {
		totals[row.Service] += row.Count
	}
	return totals
}

func servicesFromUsage(axis dateAxis, usage serviceUsageSets, tsTotals []svcCountRow) ServicesResponse {
	services := aggregateServices(usage.logTotals, usage.spanTotals, tsTotals)
	priorTotals := priorRecordTotals(usage.priorLogs, usage.priorSpans)
	spark := accumulateByService(axis, usage.dailyLogs, usage.dailySpans)
	return buildServicesResponse(services, priorTotals, spark, len(axis.dates))
}

func buildServicesResponse(services map[string]*serviceAgg, prior map[string]uint64, spark map[string]*svcSeries, n int) ServicesResponse {
	names, grandTotal, grandBytes := rankedServices(services)
	limit := min(topServiceRows, len(names))
	rows := make([]ServiceRow, 0, limit)
	var topSum, topByteSum uint64
	for _, name := range names[:limit] {
		row := buildServiceRow(name, services[name], prior[name], spark[name], n, grandTotal, grandBytes)
		topSum += row.Total
		topByteSum += row.Bytes
		rows = append(rows, row)
	}
	return ServicesResponse{
		Services: rows, TotalServices: len(names),
		TopSharePct: metrics.Percentage(topSum, grandTotal), TopShareBytesPct: metrics.Percentage(topByteSum, grandBytes),
	}
}

func rankedServices(services map[string]*serviceAgg) ([]string, uint64, uint64) {
	var totalRecords, totalBytes uint64
	names := make([]string, 0, len(services))
	for name, a := range services {
		if name == "" {
			continue
		}
		totalRecords += a.records()
		totalBytes += a.bytes()
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(services[b].records(), services[a].records()), strings.Compare(a, b))
	})
	return names, totalRecords, totalBytes
}

func buildServiceRow(name string, agg *serviceAgg, prior uint64, spark *svcSeries, n int, totalRecords, totalBytes uint64) ServiceRow {
	total, bytes := agg.records(), agg.bytes()
	var delta *float64
	if prior > 0 {
		delta = new((float64(total) - float64(prior)) / float64(prior) * 100)
	}
	counts, byteSpark := make([]uint64, n), make([]uint64, n)
	if spark != nil {
		counts, byteSpark = spark.counts, spark.bytes
	}
	return ServiceRow{
		Name: name, Env: agg.env, Logs: agg.logs, Spans: agg.spans, Timeseries: agg.timeseries,
		Total: total, Bytes: bytes, Pct: metrics.Percentage(total, totalRecords), BytesPct: metrics.Percentage(bytes, totalBytes),
		DeltaPct: delta, Spark: counts, ByteSpark: byteSpark,
	}
}

func timeseriesByType(axis dateAxis, aligned alignedSignals) TimeseriesResponse {
	return TimeseriesResponse{
		GroupBy: "type",
		Dates:   axis.dates,
		Series: []TimeseriesSeries{
			{ID: "logs", Label: "Logs", Data: aligned.logsC, ByteData: aligned.logsB},
			{ID: "spans", Label: "Spans (APM)", Data: aligned.spansC, ByteData: aligned.spansB},
			{ID: "metrics", Label: "Custom metrics", Data: aligned.metricsC, ByteData: aligned.metricsB},
		},
	}
}

type svcSeries struct {
	counts []uint64
	bytes  []uint64
}

func accumulateByService(axis dateAxis, rowSets ...[]svcDateCountRow) map[string]*svcSeries {
	n := len(axis.dates)
	perService := map[string]*svcSeries{}
	for _, rows := range rowSets {
		for _, row := range rows {
			ser := perService[row.Service]
			if ser == nil {
				ser = &svcSeries{counts: make([]uint64, n), bytes: make([]uint64, n)}
				perService[row.Service] = ser
			}
			if i, ok := axis.position(row.Day); ok {
				ser.counts[i] += row.Count
				ser.bytes[i] += row.Bytes
			}
		}
	}
	return perService
}

func timeseriesByServiceRows(axis dateAxis, logs, spans []svcDateCountRow) TimeseriesResponse {
	perService := accumulateByService(axis, logs, spans)
	ranked := rankByTotal(perService)
	series := make([]TimeseriesSeries, 0, topServiceSeries+1)
	otherC := make([]uint64, len(axis.dates))
	otherB := make([]uint64, len(axis.dates))
	for rank, name := range ranked {
		ser := perService[name]
		if rank < topServiceSeries {
			series = append(series, TimeseriesSeries{ID: name, Label: name, Data: ser.counts, ByteData: ser.bytes})
			continue
		}
		for i := range otherC {
			otherC[i] += ser.counts[i]
			otherB[i] += ser.bytes[i]
		}
	}
	if len(ranked) > topServiceSeries {
		series = append(series, TimeseriesSeries{ID: "other", Label: "Other services", Data: otherC, ByteData: otherB})
	}

	return TimeseriesResponse{GroupBy: "service", Dates: axis.dates, Series: series}
}

// rankByTotal orders services by record volume, busiest first.
func rankByTotal(perService map[string]*svcSeries) []string {
	return slices.SortedFunc(maps.Keys(perService), func(a, b string) int {
		return cmp.Or(cmp.Compare(sum(perService[b].counts), sum(perService[a].counts)), strings.Compare(a, b))
	})
}
