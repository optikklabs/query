package seriesgroup

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Point struct {
	TimeBucket time.Time `ch:"time_bucket"`
	Series     string    `ch:"series"`
	Value      float64   `ch:"value"`
}

func (p Point) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		TimeBucketMs int64   `json:"timeBucketMs"`
		Series       string  `json:"series"`
		Value        float64 `json:"value"`
	}{
		TimeBucketMs: p.TimeBucket.UnixMilli(),
		Series:       p.Series,
		Value:        p.Value,
	})
}

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository {
	return &Repository{db: db}
}

func (r *Repository) QuerySeries(
	ctx context.Context, tenantID int64, scopeCol, scopeVal string, startMs, endMs int64, def Def,
) ([]Point, error) {
	grain := timebucket.DisplayGrainSQL(endMs - startMs)
	// Resolve counter resets per series before combining series or time buckets.
	source := ` FROM optikk.metrics
 PREWHERE tenant_id=@tenantID AND metric_name IN @metricNames
 AND timestamp>=@start AND timestamp<@end AND ` + scopeCol + `=@scopeVal`
	query := `SELECT ` + grain + ` AS time_bucket, ` + def.LabelSQL + ` AS series,
 avg(value) AS value` + source
	readStart := startMs
	if def.Agg == Rate {
		readStart -= time.Hour.Milliseconds()
		query = `WITH samples AS (
 SELECT fingerprint,timestamp,temporality,` + def.LabelSQL + ` AS series,max(value) AS reading` + source + `
 GROUP BY fingerprint,timestamp,temporality,series
 ), changes AS (
 SELECT timestamp,series,temporality,row_number() OVER win AS idx,
 if(temporality='Delta' OR reading < lagInFrame(reading) OVER win, reading, reading-lagInFrame(reading) OVER win) AS delta
 FROM samples WINDOW win AS (PARTITION BY fingerprint ORDER BY timestamp ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW))
 SELECT ` + grain + ` AS time_bucket,series,
 sum(delta)*1000 / (least(toUnixTimestamp64Milli(@end),toInt64(toUnixTimestamp(time_bucket))*1000+@bucketGrainSec*1000)
 - greatest(toUnixTimestamp64Milli(@displayStart),toInt64(toUnixTimestamp(time_bucket))*1000)) AS value
 FROM changes WHERE timestamp>=@displayStart AND (temporality='Delta' OR idx>1)`
	}
	query += ` GROUP BY time_bucket,series ORDER BY time_bucket,series`
	args := chargs.WithMetricNames(chargs.RangeArgs(tenantID, readStart, endMs), def.MetricNames)
	if def.Agg == Rate {
		args = timebucket.WithBucketGrainSec(args, startMs, endMs)
		args = append(args, chargs.Millis("displayStart", startMs))
	}
	args = append(args, clickhouse.Named("scopeVal", scopeVal))
	var rows []Point
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "seriesgroup.QuerySeries."+scopeCol,
		&rows, query, args...)
	return rows, err
}
