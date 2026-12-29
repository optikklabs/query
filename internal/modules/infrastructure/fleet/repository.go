package fleet

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

const maxFleetPods = 200

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

type FleetPodAggregateRow struct {
	Pod           string    `ch:"pod"`
	Host          string    `ch:"host"`
	Services      []string  `ch:"services"`
	RequestCount  uint64    `ch:"request_total"`
	ErrorCount    uint64    `ch:"error_total"`
	DurationMsSum float64   `ch:"duration_ms_total"`
	P95LatencyMs  float64   `ch:"p95_latency_ms"`
	LastSeen      time.Time `ch:"last_seen"`
}

func (r *Repository) QueryFleetPods(ctx context.Context, tenantID int64, startMs, endMs int64, host string) ([]FleetPodAggregateRow, error) {
	query := `
		SELECT
		    pod                                                      AS pod,
		    if(host != '', host, @defaultUnknown)                    AS host,
		    groupUniqArray(service)                                  AS services,
		    ` + spanstats.Requests + `,
		    ` + spanstats.Errors + `,
		    ` + spanstats.DurationSum + `,
		    toFloat64(quantilesTDigestMerge(0.95)(latency_state)[1]) AS p95_latency_ms,
		    max(timestamp)                                           AS last_seen
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		WHERE pod != '' AND (@hostFilter = '' OR host = @hostFilter)
		GROUP BY pod, host
		ORDER BY ` + spanstats.RequestTotal + ` DESC, pod ASC, host ASC
		LIMIT @maxFleetPods`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("defaultUnknown", shared.UnknownHost),
		clickhouse.Named("maxFleetPods", uint64(maxFleetPods)),
		clickhouse.Named("hostFilter", host),
	)
	var rows []FleetPodAggregateRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "fleet.QueryFleetPods", &rows, query, args...)
	return rows, err
}
