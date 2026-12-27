package ingestion

import (
	"context"
	"time"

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
