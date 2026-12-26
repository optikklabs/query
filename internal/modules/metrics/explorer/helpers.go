package explorer

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/optikklabs/query/internal/modules/metrics/filter"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

func normalizeMetricType(t string) string {
	normalized := strings.ToLower(t)
	switch normalized {
	case "gauge", "histogram", "summary":
		return normalized
	case "sum":
		return "counter"
	case "exponentialhistogram":
		return "exponential_histogram"
	default:
		return ""
	}
}

func applyAggregation(rows []timeseriesPointDTO, aggregation string, startMs, endMs int64, step string, cumulative, histogram bool) ([]TimeseriesPoint, error) {
	bucketSec := float64(filter.BucketDurationSeconds(startMs, endMs, step))
	out := make([]TimeseriesPoint, len(rows))
	for i, row := range rows {
		val, err := computeValue(row, aggregation, bucketSec, cumulative, histogram)
		if err != nil {
			return nil, err
		}
		out[i] = TimeseriesPoint{
			TimestampMs: row.BucketAt.UnixMilli(),
			Value:       val,
		}
	}
	return out, nil
}

func computeValue(row timeseriesPointDTO, agg string, bucketSec float64, cumulative, histogram bool) (float64, error) {
	if histogram {
		switch agg {
		case "p50", "p95", "p99":
			return quantileFor(row.Quantiles, agg)
		case "sum":
			return row.HistSum, nil
		case "count":
			return float64(row.HistCount), nil
		case "rate":
			return float64(row.HistCount) / bucketSec, nil
		case "min":
			return row.Min, nil
		case "max":
			return row.Max, nil
		case "avg":
			if row.HistCount == 0 {
				return 0, errors.New("cannot compute histogram average with zero count")
			}
			return row.HistSum / float64(row.HistCount), nil
		default:
			return 0, fmt.Errorf("unsupported histogram aggregation %q", agg)
		}
	}
	if cumulative {
		return cumulativeValue(row, agg, bucketSec)
	}
	switch agg {
	case "sum":
		return row.Sum, nil
	case "min":
		return row.Min, nil
	case "max":
		return row.Max, nil
	case "count":
		return float64(row.Count), nil
	case "rate":
		return row.Sum / bucketSec, nil
	case "avg":
		if row.Count == 0 {
			return 0, errors.New("cannot compute average with zero count")
		}
		return row.Sum / float64(row.Count), nil
	default:
		return 0, fmt.Errorf("unsupported aggregation %q", agg)
	}
}

func cumulativeValue(row timeseriesPointDTO, agg string, bucketSec float64) (float64, error) {
	switch agg {
	case "rate":
		return row.Sum / bucketSec, nil
	case "sum":
		return row.Sum, nil
	default:
		return 0, fmt.Errorf("unsupported cumulative aggregation %q", agg)
	}
}

func quantileFor(qs []float64, aggregation string) (float64, error) {
	var v float64
	switch {
	case aggregation == "p50" && len(qs) >= 1:
		v = qs[0]
	case aggregation == "p95" && len(qs) >= 2:
		v = qs[1]
	case aggregation == "p99" && len(qs) >= 3:
		v = qs[2]
	default:
		return 0, fmt.Errorf("cannot compute %s quantile from histogram data", aggregation)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("cannot compute %s quantile from histogram data", aggregation)
	}
	return v, nil
}

func toFilter(tenantID, startMs, endMs int64, step string, query MetricQuery) filter.Filters {
	tags := make([]filter.TagFilter, 0, len(query.Where))
	for _, item := range query.Where {
		tags = append(tags, filter.TagFilter{Key: item.Key, Operator: item.Operator, Values: item.Value})
	}

	return filter.Filters{
		TenantID:    tenantID,
		StartMs:     startMs,
		EndMs:       endMs,
		MetricName:  query.MetricName,
		Aggregation: query.Aggregation,
		Step:        step,
		GroupBy:     query.GroupBy,
		Tags:        tags,
	}
}

func resolveMetricKind(kind metricNameDTO) (cumulative, histogram bool, err error) {
	if kind.Variants != 1 {
		return false, false, errors.New("metric name has incompatible series types")
	}

	switch normalizeMetricType(kind.MetricType) {
	case "summary":
		return false, false, errors.New("summary metrics are not safely aggregatable")
	case "histogram", "exponential_histogram":
		return kind.Temporality == "Cumulative", true, nil
	case "counter":
		return kind.Temporality == "Cumulative" && kind.IsMonotonic, false, nil
	case "gauge":
		return false, false, nil
	default:
		return false, false, fmt.Errorf("unsupported metric type %q", kind.MetricType)
	}
}

func validateAggregationForMode(aggregation string, cumulative, histogram bool) error {
	if cumulative && !histogram && aggregation != "sum" && aggregation != "rate" {
		return fmt.Errorf("%s is not supported for cumulative counters", aggregation)
	}
	if histogram && (aggregation == "min" || aggregation == "max") {
		return fmt.Errorf("%s is not retained for distribution metrics", aggregation)
	}
	return nil
}

// shouldZeroFill reports whether empty buckets mean zero: counters and counts
// do, distributions (a missing p99) do not.
func shouldZeroFill(metricType, aggregation string, cumulativeCounter bool) bool {
	return strings.EqualFold(metricType, "sum") || cumulativeCounter || aggregation == "count" || aggregation == "rate"
}

func mapPointsToAxis(points []TimeseriesPoint, tsIndex map[int64]int, length int) []*float64 {
	values := make([]*float64, length)
	for _, p := range points {
		if idx, ok := tsIndex[p.TimestampMs]; ok {
			v := p.Value
			values[idx] = &v
		}
	}
	return values
}

func axisToSeries(points []TimeseriesPoint, tsIndex map[int64]int, length int, tags map[string]string, fillZero bool) Series {
	values := mapPointsToAxis(points, tsIndex, length)
	if fillZero {
		timebucket.ZeroFillGaps(values)
	}
	return Series{Tags: tags, Values: values}
}

func buildGroupedColumnarResult(
	rows []timeseriesPointDTO,
	points []TimeseriesPoint,
	groupKeys []string,
	startMs, endMs int64,
	step string,
	fillZero bool,
) QueryResult {
	bucketSec := filter.BucketDurationSeconds(startMs, endMs, step)
	timestamps := timebucket.BuildDenseTimestamps(startMs, endMs, bucketSec)
	if len(timestamps) == 0 {
		return QueryResult{Timestamps: []int64{}, Series: []Series{}}
	}
	tsIndex := make(map[int64]int, len(timestamps))
	for i, ts := range timestamps {
		tsIndex[ts] = i
	}
	if len(groupKeys) == 0 {
		return QueryResult{
			Timestamps: timestamps,
			Series:     []Series{axisToSeries(points, tsIndex, len(timestamps), map[string]string{}, fillZero)},
		}
	}
	if len(rows) == 0 {
		return QueryResult{Timestamps: timestamps, Series: []Series{}}
	}

	groups := make(map[string]*pointGroup)
	for i, row := range rows {
		key := groupIdentity(row.GroupValues)
		group := groups[key]
		if group == nil {
			group = &pointGroup{tags: groupTags(groupKeys, row.GroupValues)}
			groups[key] = group
		}
		group.points = append(group.points, points[i])
	}

	keys := slices.Sorted(maps.Keys(groups))

	series := make([]Series, 0, len(keys))
	for _, key := range keys {
		group := groups[key]
		series = append(series, axisToSeries(group.points, tsIndex, len(timestamps), group.tags, fillZero))
	}
	return QueryResult{Timestamps: timestamps, Series: series}
}

func groupIdentity(values []string) string {
	var b strings.Builder
	for _, value := range values {
		fmt.Fprintf(&b, "%d:%s|", len(value), value)
	}
	return b.String()
}

func groupTags(keys, values []string) map[string]string {
	tags := make(map[string]string, len(keys))
	for i, key := range keys {
		if i < len(values) {
			tags[key] = values[i]
		} else {
			tags[key] = ""
		}
	}
	return tags
}

type pointGroup struct {
	tags   map[string]string
	points []TimeseriesPoint
}
