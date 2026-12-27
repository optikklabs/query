package explorer

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/optikklabs/query/internal/shared/metricquery"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

func toFilter(tenantID, startMs, endMs int64, step string, query MetricQuery) metricquery.Filters {
	tags := make([]metricquery.TagFilter, 0, len(query.Where))
	for _, item := range query.Where {
		tags = append(tags, metricquery.TagFilter{Key: item.Key, Operator: item.Operator, Values: item.Value})
	}

	return metricquery.Filters{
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

func buildGroupedColumnarResult(rows []metricquery.Row, f metricquery.Filters) QueryResult {
	grain := metricquery.BucketDurationSeconds(f.StartMs, f.EndMs, f.Step)
	timestamps := timebucket.BuildDenseTimestamps(f.StartMs, f.EndMs, grain)
	origin := timebucket.FloorMsToBucket(f.StartMs, grain)
	groups := make(map[string]Series)
	if len(f.GroupBy) == 0 {
		groups[""] = Series{Tags: map[string]string{}, Values: make([]*float64, len(timestamps))}
	}
	for _, row := range rows {
		key := groupIdentity(row.GroupValues)
		series, ok := groups[key]
		if !ok {
			series = Series{Tags: groupTags(f.GroupBy, row.GroupValues), Values: make([]*float64, len(timestamps))}
			groups[key] = series
		}
		idx := (row.BucketAt.UnixMilli() - origin) / (grain * 1000)
		if idx >= 0 && idx < int64(len(timestamps)) {
			series.Values[idx] = row.Value
		}
	}
	result := QueryResult{StartMs: f.StartMs, EndMs: f.EndMs, TimestampsMs: timestamps, Series: make([]Series, 0, len(groups))}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		result.Series = append(result.Series, groups[key])
	}
	return result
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
