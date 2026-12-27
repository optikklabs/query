package ingestion

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"
)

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

	logs, spans, metrics := splitDailySignals(daily)
	usage := splitServiceUsage(serviceRows)
	active, top := summarizeCardinality(cardinality)
	axis := newDateAxis(startMs, endMs)
	logsC, logsB := axis.fill(logs)
	spansC, spansB := axis.fill(spans)
	metricsC, metricsB := axis.fill(metrics)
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

func splitDailySignals(rows []signalDateCountRow) (logs, spans, metrics []dateCountRow) {
	for _, row := range rows {
		value := dateCountRow{Day: row.Day, Count: row.Count, Bytes: row.Bytes}
		switch row.Signal {
		case "logs":
			logs = append(logs, value)
		case "spans":
			spans = append(spans, value)
		case "metrics":
			metrics = append(metrics, value)
		}
	}
	return logs, spans, metrics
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
