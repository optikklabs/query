package repository

import (
	"context"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type metricAverageRow struct {
	MetricName string   `ch:"metric_name"`
	TotalRows  uint64   `ch:"total_rows"`
	ValidCount uint64   `ch:"valid_count"`
	Value      *float64 `ch:"value"`
}

// QueryMetricAverages returns the fleet-wide mean usage ratio of each named
// metric that has samples in the window, keyed by metric name. Returns a
// ValidationError when a utilization metric exists without its required state.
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
