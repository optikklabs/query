package metricquery

import (
	"strings"

	"github.com/optikklabs/query/internal/shared/timebucket"
)

func BuildSelection(f Filters) (fromTable, where, selectCols, groupByCols string, args []any) {
	resourceWhere, attrWhere, args := BuildClauses(f)

	grain := BucketDurationSeconds(f.StartMs, f.EndMs, f.Step)
	fromTable = timebucket.RollupTableForGrain(grain)
	selectCols = timebucket.GrainSQL(grain) + " AS bucket_at"
	groupByCols = "bucket_at"
	where = resourceWhere + attrWhere

	groupValues := make([]string, 0, len(f.GroupBy))
	for _, key := range f.GroupBy {
		column := seriesColumn(key)
		groupByCols += ", " + column
		groupValues = append(groupValues, "toString("+column+")")
	}
	if len(groupValues) > 0 {
		selectCols += ", [" + strings.Join(groupValues, ", ") + "] AS group_values"
	}
	return fromTable, where, selectCols, groupByCols, args
}

func seriesColumn(key string) string {
	if canonical := Canonical(key); canonical != "" {
		return canonical
	}
	return AttrColumn(key)
}

func BucketDurationSeconds(startMs, endMs int64, step string) int64 {
	if step == "" {
		step = automaticStep(endMs - startMs)
	}
	return stepSeconds[step]
}

func automaticStep(windowMs int64) string {
	const hour = 3_600_000
	switch {
	case windowMs <= 2*hour:
		return "1m"
	case windowMs <= 24*hour:
		return "5m"
	case windowMs <= 168*hour:
		return "1h"
	default:
		return "1d"
	}
}

var stepSeconds = map[string]int64{"1m": 60, "5m": 300, "15m": 900, "1h": 3600, "1d": 86400}

func (f Filters) BucketSeconds(ts int64) float64 {
	end := ts + BucketDurationSeconds(f.StartMs, f.EndMs, f.Step)*1000
	return float64(min(f.EndMs, end)-max(f.StartMs, ts)) / 1000
}
