package tracelogs

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

func (r *Repository) FetchLogsByTrace(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64, limit int) ([]shared.LogRow, error) {
	const query = `
		SELECT ` + shared.LogColumns + `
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

	var rows []shared.LogRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "logsTraceLogs.FetchLogsByTrace", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
