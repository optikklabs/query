package metricquery

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Kind struct {
	MetricName  string `ch:"metric_name"`
	MetricType  string `ch:"metric_type"`
	Unit        string `ch:"unit"`
	Description string `ch:"description"`
	Temporality string `ch:"temporality"`
	IsMonotonic bool   `ch:"is_monotonic"`
	Variants    uint64 `ch:"variants"`
}

type Row struct {
	Value       *float64  `ch:"-"`
	BucketAt    time.Time `ch:"bucket_at"`
	GroupValues []string  `ch:"group_values"`
	Sum         float64   `ch:"val_sum"`
	Count       uint64    `ch:"val_count"`
	Min         float64   `ch:"val_min"`
	Max         float64   `ch:"val_max"`
	HistSum     float64   `ch:"hist_sum"`
	HistCount   uint64    `ch:"hist_count"`
	Quantiles   []float64 `ch:"quantiles"`
}

func ResolveMetricKinds(
	ctx context.Context, db clickhouse.Conn,
	tenantID, startMs, endMs int64,
	metricNames []string,
) (map[string]Kind, error) {
	if len(metricNames) == 0 {
		return map[string]Kind{}, nil
	}

	// metrics_series replaces metadata within six-hour identity buckets. Widen
	// the requested range so the surviving representative still classifies data
	// near either boundary.
	query := `
		SELECT metric_name,
		       argMax(ms.temporality, (ms.timestamp, ms.fingerprint))  AS temporality,
		       argMax(ms.is_monotonic, (ms.timestamp, ms.fingerprint)) AS is_monotonic,
		       argMax(ms.metric_type, (ms.timestamp, ms.fingerprint))  AS metric_type,
		       uniqExact((ms.temporality, ms.is_monotonic, ms.metric_type,ms.unit)) AS variants
		FROM optikk.metrics_series AS ms
		PREWHERE ms.tenant_id     = @tenantID
		     AND ms.metric_name IN @metricNames
		     AND ms.timestamp >= @start - INTERVAL 6 HOUR
		     AND ms.timestamp < @end + INTERVAL 6 HOUR
		GROUP BY metric_name`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("metricNames", metricNames),
	)

	var rows []Kind
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), db, "metrics.ResolveMetricKinds", &rows, query, args...); err != nil {
		return nil, err
	}

	kinds := make(map[string]Kind, len(rows))
	for _, row := range rows {
		kinds[row.MetricName] = row
	}
	return kinds, nil
}

func (f *Filters) PrepareWindow(now time.Time) error {
	displayStart := f.StartMs
	if f.Step == "" {
		f.Step = automaticStep(f.EndMs - displayStart)
	}
	grain := stepSeconds[f.Step]
	if grain == 0 {
		return errorcode.ValidationError{Msg: "unsupported metric step"}
	}
	sourceStep := timebucket.SourceGrainSeconds(grain)
	retention := map[int64]int64{60: 7, 300: 14, 3600: 30}[sourceStep]
	if f.Cumulative {
		retention = 2
	}
	oldest := now.UTC().AddDate(0, 0, -int(retention)).UnixMilli()
	if displayStart < oldest-60000 {
		return errorcode.ValidationError{Msg: fmt.Sprintf("metric resolution retains %d days, earliest start is %s", retention, time.UnixMilli(oldest).UTC().Format(time.RFC3339))}
	}
	raw := !f.Cumulative && (displayStart%(sourceStep*1000) != 0 || f.EndMs%(sourceStep*1000) != 0)
	if raw && displayStart < now.Add(-48*time.Hour).UnixMilli() {
		// Older rollups only have complete source intervals. Report their effective bounds.
		f.StartMs = timebucket.FloorMsToBucket(displayStart+sourceStep*1000-1, sourceStep)
		f.EndMs = timebucket.FloorMsToBucket(f.EndMs, sourceStep)
		raw = false
		if f.EndMs <= f.StartMs {
			return errorcode.ValidationError{Msg: "no complete intervals in selected range"}
		}
	}
	f.raw = raw
	return nil
}

func QuerySeries(ctx context.Context, db clickhouse.Conn, f Filters) ([]Row, error) {
	fromTable, where, selectCols, groupByCols, filterArgs := BuildSelection(f)
	if f.Scalar {
		selectCols = "toDateTime64(@start,3) AS bucket_at"
	}
	displayStart := f.StartMs
	if f.Cumulative {
		f.StartMs = displayStart - int64(time.Hour/time.Millisecond)
	}

	var sql string
	switch {
	case f.Histogram && f.Cumulative:
		sql = cumulativeHistogramSQL(where, selectCols, groupByCols, len(f.GroupBy) > 0)
	case f.raw:
		sql = rawSQL(where, selectCols, groupByCols, f.Histogram && strings.HasPrefix(f.Aggregation, "p"))
	case f.Histogram && strings.HasPrefix(f.Aggregation, "p"):
		sql = histogramQuantileSQL(fromTable, where, selectCols, groupByCols)
	case f.Cumulative:
		sql = cumulativeRollupSQL("optikk.metrics", where, selectCols, groupByCols, len(f.GroupBy) > 0)
	default:
		sql = deltaRollupSQL(fromTable, where, selectCols, groupByCols)
	}

	args := append(metricArgs(f), filterArgs...)
	if f.Cumulative {
		args = append(args, chargs.Millis("displayStart", displayStart))
	}

	var rows []Row
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), db, "metrics.QuerySeries", &rows, sql, args...)
	if err != nil {
		return nil, err
	}
	f.StartMs = displayStart
	for i, row := range rows {
		seconds := f.BucketSeconds(row.BucketAt.UnixMilli())
		if f.Scalar {
			seconds = float64(f.EndMs-displayStart) / 1000
			rows[i].BucketAt = time.UnixMilli(displayStart)
		}
		value, err := computeValue(row, f.Aggregation, seconds, f.Cumulative, f.Histogram)
		if err != nil {
			return nil, errorcode.ValidationError{Msg: err.Error()}
		}
		if !math.IsNaN(value) && !math.IsInf(value, 0) {
			rows[i].Value = &value
		}
	}
	return rows, nil
}

func metricsPrewhere(fromTable, where string) string {
	return `FROM ` + fromTable + `
		PREWHERE tenant_id     = @tenantID
		     AND metric_name = @metricName
		     AND timestamp >= @start AND timestamp < @end` + where
}

func rawSQL(where, selectCols, groupByCols string, quantiles bool) string {
	values := "sum(value) AS val_sum,count() AS val_count,min(value) AS val_min,max(value) AS val_max,sum(hist_sum) AS hist_sum,sum(hist_count) AS hist_count"
	if quantiles {
		values = `quantilesPrometheusHistogramArray(0.5, 0.95, 0.99)(
 if(length(hist_counts)=length(hist_buckets)+1,arrayPushBack(hist_buckets,inf),emptyArrayFloat64()),
 if(length(hist_counts)=length(hist_buckets)+1,arrayCumSum(hist_counts),emptyArrayUInt64())) AS quantiles`
	}
	return aggregateSQL("optikk.metrics", where, selectCols, groupByCols, values)
}

func aggregateSQL(table, where, selectCols, groupByCols, values string) string {
	return "SELECT " + selectCols + ", " + values + " " + metricsPrewhere(table, where) + " GROUP BY " + groupByCols + " ORDER BY bucket_at ASC SETTINGS max_execution_time=30"
}

func deltaRollupSQL(fromTable, where, selectCols, groupByCols string) string {
	return aggregateSQL(fromTable, where, selectCols, groupByCols, `sum(val_sum) AS val_sum, sum(val_count) AS val_count,min(val_min) AS val_min,max(val_max) AS val_max,sum(hist_sum) AS hist_sum,sum(hist_count) AS hist_count`)
}

func histogramQuantileSQL(fromTable, where, selectCols, groupByCols string) string {
	return aggregateSQL(fromTable, where, selectCols, groupByCols, "quantilesPrometheusHistogramMerge(0.5, 0.95, 0.99)(latency_state) AS quantiles")
}

func cumulativeRollupSQL(fromTable, where, selectCols, groupByCols string, grouped bool) string {
	resultCols := "bucket_at"
	if grouped {
		resultCols += ", group_values"
	}
	return `
		WITH
		per_series AS (
			SELECT fingerprint, timestamp AS sample_at, ` + selectCols + `,
			       max(value) AS cval
			` + metricsPrewhere(fromTable, where) + `
			GROUP BY fingerprint, sample_at, ` + groupByCols + `
		),
		increases AS (
			SELECT sample_at, ` + resultCols + `,
			       row_number() OVER w = 1 AS is_first,
			       if(cval < lagInFrame(cval) OVER w, cval,
			          cval - lagInFrame(cval) OVER w) AS increase
			FROM per_series
			WINDOW w AS (
				PARTITION BY fingerprint
				ORDER BY sample_at
				ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
			)
		)
		SELECT ` + resultCols + `,
		       sum(increase) AS val_sum,
		       toUInt64(0)   AS val_count,
		       toFloat64(0)  AS val_min,
		       toFloat64(0)  AS val_max
		FROM increases
		WHERE NOT is_first AND sample_at >= @displayStart
		GROUP BY ` + resultCols + `
		ORDER BY bucket_at ASC
		SETTINGS max_execution_time = 30`
}

// cumulativeHistogramSQL turns each series' cumulative histogram into
// per-sample increases, as cumulativeRollupSQL does for counters: a drop in
// count or a changed bucket layout is a reset. The increases then merge
// across series like the delta rollups (see 05_metrics_rollups.sql).
func cumulativeHistogramSQL(where, selectCols, groupByCols string, grouped bool) string {
	resultCols := "bucket_at"
	if grouped {
		resultCols += ", group_values"
	}
	return `
		WITH
		per_series AS (
			SELECT fingerprint, timestamp AS sample_at, ` + selectCols + `,
			       any(hist_buckets) AS bounds,
			       any(hist_counts)  AS counts,
			       any(hist_sum)     AS hsum,
			       any(hist_count)   AS hcount
			FROM optikk.metrics
			PREWHERE tenant_id     = @tenantID
			     AND metric_name = @metricName
			     AND timestamp >= @start AND timestamp < @end` + where + `
			GROUP BY fingerprint, sample_at, ` + groupByCols + `
		),
		increases AS (
			SELECT sample_at, ` + resultCols + `, bounds,
			       row_number() OVER w = 1 AS is_first,
			       hcount < lagInFrame(hcount) OVER w OR bounds != lagInFrame(bounds) OVER w AS is_reset,
			       multiIf(is_first, toUInt64(0), is_reset, hcount, toUInt64(hcount - lagInFrame(hcount) OVER w)) AS dcount,
			       multiIf(is_first, 0., is_reset, hsum, hsum - lagInFrame(hsum) OVER w) AS dsum,
			       multiIf(is_first, arrayMap(c -> toUInt64(0), counts),
			               is_reset, counts,
			               arrayMap((c, p) -> toUInt64(if(c > p, c - p, 0)), counts, lagInFrame(counts) OVER w)) AS dcounts
			FROM per_series
			WINDOW w AS (
				PARTITION BY fingerprint
				ORDER BY sample_at
				ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
			)
		)
		SELECT ` + resultCols + `,
		       sum(dsum)   AS hist_sum,
		       sum(dcount) AS hist_count,
		       quantilesPrometheusHistogramArray(0.5, 0.95, 0.99)(
		           if(length(dcounts) = length(bounds) + 1, arrayPushBack(bounds, inf), emptyArrayFloat64()),
		           if(length(dcounts) = length(bounds) + 1, arrayCumSum(dcounts), emptyArrayUInt64())
		       ) AS quantiles
		FROM increases
		WHERE NOT is_first AND sample_at >= @displayStart
		GROUP BY ` + resultCols + `
		HAVING sum(dcount) > 0
		ORDER BY bucket_at ASC
		SETTINGS max_execution_time = 30`
}

func metricArgs(f Filters) []any {
	return append(chargs.RangeArgs(f.TenantID, f.StartMs, f.EndMs), clickhouse.Named("metricName", f.MetricName))
}
