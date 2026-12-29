package latency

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

type LatencyRaw struct {
	BucketAt time.Time `ch:"bucket_at"`
	GroupBy  string    `ch:"group_by"`
	QS       []float64 `ch:"qs"`
}

func (r *Repository) GetLatencyBySystem(ctx context.Context, tenantID, startMs, endMs int64, f shared.Filters) ([]LatencyRaw, error) {
	filterWhere, filterArgs := shared.BuildMetricsClauses(f)
	query := `
		SELECT ` + timebucket.DisplayGrainSQL(endMs-startMs) + ` AS bucket_at,
		       db_system                                        AS group_by,
		       quantilesTDigestMerge(0.5, 0.95, 0.99)(latency_state) AS qs
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		WHERE ` + spanstats.DBSpanPred + filterWhere + `
		GROUP BY bucket_at, group_by
		ORDER BY bucket_at, group_by`

	args := append(chargs.RangeArgs(tenantID, startMs, endMs), filterArgs...)
	var rows []LatencyRaw
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "latency.GetLatencyBySystem", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
