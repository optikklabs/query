package repository

import (
	"context"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/filter"
	"github.com/optikklabs/query/internal/modules/logs/models"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

// ListLogs returns up to limit rows; callers pass limit+1 to detect more.
func (r *Repository) ListLogs(ctx context.Context, f filter.Filters, limit int, cur *models.Cursor) ([]models.LogRow, error) {
	prewhere, where, args := filter.BuildClauses(f)
	if cur != nil {
		prewhere += ` AND (ts_bucket, timestamp) <= (@curBucket, @curTs)`
		where += ` AND (ts_bucket, timestamp, log_id) < (@curBucket, @curTs, @curLid)`
		args = append(args,
			clickhouse.Named("curBucket", timebucket.LogBucket(cur.Timestamp.UnixMilli())),
			chargs.Nanos("curTs", cur.Timestamp),
			clickhouse.Named("curLid", cur.LogID),
		)
	}
	args = append(args, clickhouse.Named("pgLimit", uint64(limit)))

	query := `
		SELECT ` + models.LogColumns + `
		FROM optikk.logs
		` + prewhere + ` ` + where + `
		ORDER BY ts_bucket DESC, timestamp DESC, log_id DESC
		LIMIT @pgLimit`

	var rows []models.LogRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "logs.ListLogs", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

var suggestResourceColumns = map[string]string{
	"service":     "service",
	"host":        "host",
	"pod":         "pod",
	"container":   "container",
	"environment": "environment",
}

func IsSuggestableScalarField(field string) bool {
	if field == "severity_text" {
		return true
	}
	_, ok := suggestResourceColumns[field]
	return ok
}

func (r *Repository) SuggestScalar(ctx context.Context, tenantID, startMs, endMs int64, field, prefix string, limit int) ([]models.Suggestion, error) {
	if field == "severity_text" {
		return r.suggestScalar(ctx, "suggest.SuggestSeverity", tenantID, startMs, endMs, "upper(severity_text)", prefix, limit)
	}
	column, ok := suggestResourceColumns[field]
	if !ok {
		return nil, errorcode.ValidationError{Msg: "suggest: unknown scalar field " + field}
	}
	return r.suggestScalar(ctx, "suggest.SuggestResource", tenantID, startMs, endMs, column, prefix, limit)
}

func (r *Repository) suggestScalar(ctx context.Context, op string, tenantID, startMs, endMs int64, column, prefix string, limit int) ([]models.Suggestion, error) {
	source, args := aggregateSource(filter.Filters{TenantID: tenantID, StartMs: startMs, EndMs: endMs},
		column+" AS value", column+" AS value", "value")
	query := `
		SELECT value, sum(log_count) AS count
		FROM ` + source + `
		WHERE value != ''
		  AND (length(@prefix) = 0 OR positionCaseInsensitive(value, @prefix) > 0)
		GROUP BY value
		ORDER BY count DESC, value ASC
		LIMIT @limit`
	args = append(args, clickhouse.Named("prefix", prefix), clickhouse.Named("limit", uint64(limit)))
	return r.runSuggest(ctx, op, query, args)
}

func (r *Repository) SuggestAttribute(ctx context.Context, tenantID, startMs, endMs int64, attrKey, prefix string, limit int) ([]models.Suggestion, error) {
	const query = `
		SELECT attributes_string[@attrKey] AS value,
		       count()                     AS count
		FROM optikk.logs
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND ts_bucket BETWEEN @startBucket AND @endBucket
		WHERE value != ''
		  AND (length(@prefix) = 0 OR positionCaseInsensitive(value, @prefix) > 0)
		GROUP BY value
		ORDER BY count DESC, value ASC
		LIMIT @limit`
	args := append(suggestArgs(tenantID, startMs, endMs, prefix, limit),
		clickhouse.Named("attrKey", strings.TrimPrefix(attrKey, "@")),
	)
	return r.runSuggest(ctx, "suggest.SuggestAttribute", query, args)
}

func (r *Repository) runSuggest(ctx context.Context, op, query string, args []any) ([]models.Suggestion, error) {
	var rows []filterutil.SuggestionRow
	if err := dbutil.SelectCH(dbutil.DashboardCtx(ctx), r.db, op, &rows, query, args...); err != nil {
		return nil, err
	}
	return filterutil.MapSuggestionRows(rows), nil
}

func suggestArgs(tenantID, startMs, endMs int64, prefix string, limit int) []any {
	return []any{
		clickhouse.Named("tenantID", uint32(tenantID)),
		chargs.Millis("start", startMs),
		chargs.Millis("end", endMs),
		clickhouse.Named("startBucket", timebucket.LogBucket(startMs)),
		clickhouse.Named("endBucket", timebucket.LogBucket(endMs)),
		clickhouse.Named("prefix", prefix),
		clickhouse.Named("limit", uint64(limit)),
	}
}
