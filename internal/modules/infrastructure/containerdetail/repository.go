package containerdetail

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesdefs"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db     clickhouse.Conn
	series *seriesgroup.Repository
}

func NewRepository(db clickhouse.Conn) *Repository {
	return &Repository{db: db, series: seriesgroup.NewRepository(db)}
}

type PodMetaRow struct {
	LastSeen     *time.Time `ch:"last_seen"`
	Host         string     `ch:"host_any"`
	Containers   []string   `ch:"containers"`
	Services     []string   `ch:"services"`
	Environments []string   `ch:"environments"`
	Namespaces   []string   `ch:"namespaces"`
	MetricNames  []string   `ch:"metric_names"`
}

type PodREDRow struct {
	RequestCount  uint64  `ch:"request_total"`
	ErrorCount    uint64  `ch:"error_total"`
	DurationMsSum float64 `ch:"duration_ms_total"`
	P95LatencyMs  float64 `ch:"p95_latency_ms"`
}

type metricAverageRow struct {
	MetricName string   `ch:"metric_name"`
	TotalRows  uint64   `ch:"total_rows"`
	ValidCount uint64   `ch:"valid_count"`
	Value      *float64 `ch:"value"`
}

func (r *Repository) QueryPodSeries(ctx context.Context, tenantID int64, pod string, startMs, endMs int64, def seriesgroup.Def) ([]SeriesPoint, error) {
	return r.series.QuerySeries(ctx, tenantID, "pod", pod, startMs, endMs, def)
}

func (r *Repository) QueryPodMeta(ctx context.Context, tenantID int64, pod string, startMs, endMs int64) (PodMetaRow, error) {
	query := `
		SELECT
		    maxOrNull(timestamp)                                                  AS last_seen,
		    argMaxIf(host, (timestamp, fingerprint), host != '')                  AS host_any,
		    groupUniqArrayIf(container, container != '')                          AS containers,
		    groupUniqArrayIf(service, service != '')                              AS services,
		    groupUniqArrayIf(environment, environment != '')                      AS environments,
		    groupUniqArrayIf(k8s_namespace, k8s_namespace != '')                  AS namespaces,
		    groupUniqArrayIf(metric_name, metric_name IN @podMetricNames)         AS metric_names
		FROM optikk.metrics_series
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE pod = @pod`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("pod", pod),
		clickhouse.Named("podMetricNames", seriesdefs.Pod.MetricNames()),
	)
	var row PodMetaRow
	err := dbutil.QueryRowCH(dbutil.OverviewCtx(ctx), r.db, "containerdetail.QueryPodMeta", &row, query, args...)
	return row, err
}

func (r *Repository) QueryPodRED(ctx context.Context, tenantID int64, pod string, startMs, endMs int64) (PodREDRow, error) {
	query := `
		SELECT
		    ` + spanstats.Requests + `,
		    ` + spanstats.Errors + `,
		    ` + spanstats.DurationSum + `,
		    toFloat64(quantilesTDigestMerge(0.95)(latency_state)[1]) AS p95_latency_ms
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND pod = @pod`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("pod", pod),
	)
	var row PodREDRow
	err := dbutil.QueryRowCH(dbutil.OverviewCtx(ctx), r.db, "containerdetail.QueryPodRED", &row, query, args...)
	return row, err
}

// QueryMetricAverages returns the fleet-wide mean usage ratio of each named
// metric that has samples in the window, keyed by metric name.
func (r *Repository) QueryMetricAverages(ctx context.Context, tenantID, startMs, endMs int64, metricNames []string) (map[string]float64, error) {
	query := `
		SELECT metric_name,
		       ` + infraconsts.UtilizationContractColsSQL + `
		FROM ` + timebucket.MetricsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end
		GROUP BY metric_name`
	args := chargs.WithMetricNames(chargs.RangeArgs(tenantID, startMs, endMs), metricNames)
	var rows []metricAverageRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "infrastructure.QueryMetricAverages", &rows, query, args...); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, row := range rows {
		if msg := infraconsts.InvalidUtilizationMsg(row.MetricName, row.TotalRows, row.ValidCount, row.Value); msg != "" {
			return nil, errorcode.ValidationError{Msg: msg}
		}
		out[row.MetricName] = *row.Value
	}
	return out, nil
}
