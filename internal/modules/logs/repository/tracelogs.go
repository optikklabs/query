package repository

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/models"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

func (r *Repository) FetchLogsByTrace(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64, limit int) ([]models.LogRow, error) {
	const query = `
		SELECT ` + models.LogColumns + `
		FROM optikk.logs
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND ts_bucket BETWEEN @startBucket AND @endBucket
		     AND trace_id = @traceID
		ORDER BY timestamp ASC, log_id ASC
		LIMIT @limit`

	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("startBucket", timebucket.LogBucket(startMs)),
		clickhouse.Named("endBucket", timebucket.LogBucket(endMs)),
		clickhouse.Named("traceID", traceID),
		clickhouse.Named("limit", uint64(limit)),
	)

	var rows []models.LogRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "logsTraceLogs.FetchLogsByTrace", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
