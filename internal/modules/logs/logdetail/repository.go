package logdetail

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

func (r *Repository) GetByID(ctx context.Context, tenantID int64, logID string, startMs, endMs int64) (shared.LogRow, error) {
	args := []any{
		clickhouse.Named("tenantID", uint32(tenantID)),
		clickhouse.Named("logID", logID),
		chargs.Millis("start", startMs),
		chargs.Millis("end", endMs),
		clickhouse.Named("startBucket", timebucket.LogBucket(startMs)),
		clickhouse.Named("endBucket", timebucket.LogBucket(endMs)),
	}

	query := `
		SELECT ` + shared.LogColumns + `
		FROM optikk.logs
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND ts_bucket BETWEEN @startBucket AND @endBucket
		     AND log_id = @logID
		LIMIT 1`

	var row shared.LogRow
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "logsDetail.GetByID", &row, query, args...)
	return row, err
}
