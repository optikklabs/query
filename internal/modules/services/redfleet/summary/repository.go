package summary

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

// service_hosts stays: the host set is span-derived, so it cannot come from the
// metrics rollup.
func saturationCTEs(startMs, endMs int64) string {
	return `
		WITH service_hosts AS (
		    SELECT DISTINCT host
		    FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		    PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		      AND service = @serviceName AND host != ''
		)`
}

// saturationScope keeps the service's own series and its hosts' series; state
// contract enforcement happens in UtilizationContractColsSQL without silent drops.
const saturationScope = `
		WHERE (service = @serviceName OR (host != '' AND host IN service_hosts))`

func saturationArgs(tenantID, startMs, endMs int64, serviceName string, metricNames []string) []any {
	return append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("serviceName", serviceName),
		clickhouse.Named("metricNames", metricNames),
	)
}

func (r *Repository) GetServiceSaturationAggs(
	ctx context.Context, tenantID int64, startMs, endMs int64, serviceName string, metricNames []string,
) ([]ServiceMetricRow, error) {
	query := saturationCTEs(startMs, endMs) + `
		SELECT
		    @serviceName AS service,
		    metric_name,
		    ` + infraconsts.UtilizationContractColsSQL + `
		FROM ` + timebucket.MetricsRollup(startMs, endMs) + `
		PREWHERE tenant_id     = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end` + saturationScope + `
		GROUP BY metric_name`

	var rows []ServiceMetricRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "redfleet.GetServiceSaturationAggs",
		&rows, query, saturationArgs(tenantID, startMs, endMs, serviceName, metricNames)...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if msg := infraconsts.InvalidUtilizationMsg(row.MetricName, row.TotalRows, row.ValidCount, row.Value); msg != "" {
			return nil, errorcode.ValidationError{Msg: msg}
		}
	}
	return rows, nil
}

func (r *Repository) GetServiceSaturationTimeSeries(
	ctx context.Context, tenantID int64, startMs, endMs int64, serviceName string, metricNames []string,
) ([]SaturationPointRow, error) {
	query := saturationCTEs(startMs, endMs) + `
		SELECT
		    ` + timebucket.DisplayGrainSQL(endMs-startMs) + ` AS bucket_at,
		    metric_name,
		    ` + infraconsts.UtilizationContractColsSQL + `
		FROM ` + timebucket.MetricsRollup(startMs, endMs) + `
		PREWHERE tenant_id     = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end` + saturationScope + `
		GROUP BY bucket_at, metric_name
		ORDER BY bucket_at ASC`

	var rows []SaturationPointRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "redfleet.GetServiceSaturationTimeSeries",
		&rows, query, saturationArgs(tenantID, startMs, endMs, serviceName, metricNames)...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if msg := infraconsts.InvalidUtilizationMsg(row.MetricName, row.TotalRows, row.ValidCount, row.Value); msg != "" {
			return nil, errorcode.ValidationError{Msg: msg}
		}
	}
	return rows, nil
}
