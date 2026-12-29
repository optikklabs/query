package explorer

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/saturation/database/shared"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

const (
	seriesDBSystem = "attributes['db.system']"
	seriesDBSpan   = seriesDBSystem + " != ''"
)

type SystemSummaryRaw struct {
	DBSystem     string    `ch:"db_system"`
	QueryCount   uint64    `ch:"query_count"`
	ErrorCount   uint64    `ch:"error_count"`
	AvgLatencyMs float64   `ch:"avg_latency_ms"`
	P95Ms        float64   `ch:"p95_ms"`
	Region       string    `ch:"region"`
	LastSeen     time.Time `ch:"last_seen"`
}

type connRaw struct {
	DBSystem string `ch:"db_system"`
	Active   int64  `ch:"active_count"`
}

func (r *Repository) GetSystemSummariesRaw(ctx context.Context, tenantID, startMs, endMs int64) ([]SystemSummaryRaw, error) {
	query := `
		SELECT db_system                                                AS db_system,
		       sum(request_count)                                       AS query_count,
		       sumIf(request_count, ` + spanstats.ErrorPred + `)        AS error_count,
		       sum(duration_ms_sum) / nullIf(sum(request_count), 0)     AS avg_latency_ms,
		       toFloat64(quantilesTDigestMerge(0.95)(latency_state)[1]) AS p95_ms,
		       arrayElement(topKWeightedIf(1)(cloud_region, request_count, cloud_region != ''), 1) AS region,
		       max(timestamp)                                           AS last_seen
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		WHERE ` + spanstats.DBSpanPred + `
		GROUP BY db_system
		ORDER BY query_count DESC, db_system ASC`

	args := chargs.RangeArgs(tenantID, startMs, endMs)
	var rows []SystemSummaryRaw
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "datastoreSystems.GetSystemSummariesRaw", &rows, query, args...)
	return rows, err
}

func (r *Repository) GetActiveConnectionsBySystem(ctx context.Context, tenantID, startMs, endMs int64) (map[string]int64, error) {
	query := activeConnectionsQuery(timebucket.MetricsRollup(startMs, endMs))
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("metricName", shared.MetricDBSQLConnectionOpen),
	)
	var rows []connRaw
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "datastoreSystems.GetActiveConnectionsBySystem", &rows, query, args...); err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.DBSystem] = row.Active
	}
	return out, nil
}

// The per-fingerprint level stays: argMaxMerge is the latest value per series,
// then summed per system. Non-finite totals are excluded rather than coerced to 0.
func activeConnectionsQuery(rollupTable string) string {
	return `
		SELECT db_system,
		       toInt64(round(sum(latest_value))) AS active_count
		FROM (
		    SELECT ` + seriesDBSystem + ` AS db_system,
		           fingerprint,
		           argMaxMerge(val_last) AS latest_value
		    FROM ` + rollupTable + `
		    PREWHERE tenant_id     = @tenantID
		         AND metric_name = @metricName
		         AND timestamp >= @start AND timestamp < @end
		    WHERE ` + seriesDBSpan + `
		    GROUP BY db_system, fingerprint
		)
		GROUP BY db_system
		HAVING isFinite(sum(latest_value))`
}
