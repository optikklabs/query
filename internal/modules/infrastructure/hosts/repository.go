package hosts

import (
	"context"
	"slices"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

type HostMetricRow struct {
	Host       string   `ch:"host"`
	MetricName string   `ch:"metric_name"`
	TotalRows  uint64   `ch:"total_rows"`
	ValidCount uint64   `ch:"valid_count"`
	Value      *float64 `ch:"value"`
}

type HostSpansRow struct {
	Host         string    `ch:"host"`
	Zone         string    `ch:"zone"`
	RequestCount uint64    `ch:"request_total"`
	ErrorCount   uint64    `ch:"error_total"`
	P99Ms        float64   `ch:"p99_ms"`
	LastSeen     time.Time `ch:"last_seen"`
}

var utilizationMetricNames = slices.Concat(infraconsts.CPUMetrics, infraconsts.MemoryMetrics, infraconsts.DiskMetrics)

func (r *Repository) QueryHostUtilization(ctx context.Context, tenantID, startMs, endMs int64) ([]HostMetricRow, error) {
	query := `
		SELECT
		    host,
		    metric_name,
		    ` + infraconsts.UtilizationContractColsSQL + `
		FROM ` + timebucket.MetricsRollup(startMs, endMs) + `
		PREWHERE tenant_id     = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end
		     AND host != ''
		GROUP BY host, metric_name
		ORDER BY host, metric_name
		LIMIT 500`

	args := chargs.WithMetricNames(chargs.RangeArgs(tenantID, startMs, endMs), utilizationMetricNames)
	var rows []HostMetricRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "hosts.QueryHostUtilization", &rows, query, args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if msg := infraconsts.InvalidUtilizationMsg(row.MetricName, row.TotalRows, row.ValidCount, row.Value); msg != "" {
			return nil, errorcode.ValidationError{Msg: msg}
		}
	}
	return rows, nil
}

func (r *Repository) QueryHostSpans(ctx context.Context, tenantID, startMs, endMs int64, serviceName string) ([]HostSpansRow, error) {
	query := `
		SELECT
		    if(host != '', host, @unknownHost)                       AS host,
		    argMax(environment, (timestamp, environment))            AS zone,
		    ` + spanstats.Requests + `,
		    ` + spanstats.Errors + `,
		    toFloat64(quantilesTDigestMerge(0.99)(latency_state)[1]) AS p99_ms,
		    max(timestamp)                                           AS last_seen
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND service = @serviceName
		GROUP BY host
		ORDER BY ` + spanstats.RequestTotal + ` DESC, host ASC
		LIMIT 200`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("serviceName", serviceName),
		clickhouse.Named("unknownHost", shared.UnknownHost),
	)
	var rows []HostSpansRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "hosts.QueryHostSpans", &rows, query, args...)
	return rows, err
}
