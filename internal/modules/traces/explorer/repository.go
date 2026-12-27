package explorer

import (
	"context"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/spanfilter"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository {
	return &Repository{db: db}
}

func buildScanClauses(c spanfilter.Clauses) (queryPrefix, prewhere, where string) {
	var ctes []string
	prewhere = `PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end`
	where = `WHERE 1=1` + c.Root

	if c.HasSpanMatch() {
		inner := `SELECT trace_id FROM optikk.spans PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end` + c.Resource
		ctes = append(ctes, `matched AS (`+inner+` WHERE 1=1`+c.Span+` GROUP BY trace_id)`)
		where += ` AND trace_id IN matched`
	}

	if len(ctes) > 0 {
		queryPrefix = `WITH ` + strings.Join(ctes, `, `) + `
`
	}
	return queryPrefix, prewhere, where
}

func (r *Repository) Query(ctx context.Context, req QueryRequest, cur *TraceCursor) ([]traceIndexRowDTO, error) {
	c := spanfilter.TraceClauses(req.Filters)
	prefix, prewhere, where := buildScanClauses(c)
	args := c.Args

	if cur != nil {
		where += ` AND (timestamp, trace_id, span_id) < (@curStart, @curTraceID, @curSpanID)`
		args = append(args,
			chargs.Nanos("curStart", cur.Timestamp),
			clickhouse.Named("curTraceID", cur.TraceID),
			clickhouse.Named("curSpanID", cur.SpanID),
		)
	}
	args = append(args, clickhouse.Named("pgLimit", uint64(req.Limit+1)))

	query := prefix + `SELECT
			trace_id,
			span_id,
			timestamp                                                  AS start_time,
			duration_nano                                              AS duration_ns,
			service                                                    AS root_service,
			name                                                       AS root_operation,
				status_code_string                                         AS root_status, is_error=1 AS root_error,
				http_method                                                AS root_http_method,
				if(response_status_code = '0', '', response_status_code)    AS root_http_status,
				http_route                                                  AS root_endpoint,
				environment                                                 AS environment
		FROM optikk.spans_root ` + prewhere + ` ` + where + ` ORDER BY timestamp DESC, trace_id DESC, span_id DESC LIMIT @pgLimit`

	var rows []traceIndexRowDTO
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "traces.Query", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) EnrichTraces(ctx context.Context, tenantID int64, traceIDs []string, start, end time.Time) ([]traceAggRow, error) {
	if len(traceIDs) == 0 {
		return nil, nil
	}
	const query = `
		SELECT trace_id,
		       count()                                              AS span_count,
		       countIf(is_error = 1)                                AS error_count,
		       min(timestamp)                                       AS start_time,
		       max(timestamp + toIntervalNanosecond(duration_nano)) AS end_time,
		       groupUniqArray(service)                              AS service_set
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND trace_id IN @traceIDs
		GROUP BY trace_id
		LIMIT 500`

	var rows []traceAggRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "traces.EnrichTraces", &rows, query,
		clickhouse.Named("tenantID", uint32(tenantID)),
		chargs.Millis("start", start.UnixMilli()),
		chargs.Millis("end", end.UnixMilli()),
		clickhouse.Named("traceIDs", traceIDs),
	); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) QueryFacets(ctx context.Context, req FacetsRequest) ([]facetDimRow, error) {
	c := spanfilter.TraceClauses(req.Filters)
	prefix, prewhere, where := buildScanClauses(c)
	query := prefix + `SELECT
			multiIf(
				grouping(service) = 0, 'service',
				grouping(name) = 0, 'operation',
				grouping(http_method) = 0, 'http_method',
				grouping(response_status_code) = 0, 'http_status',
				grouping(status_code_string) = 0, 'status',
				''
			) as dim,
			multiIf(
				grouping(service) = 0, service,
				grouping(name) = 0, name,
				grouping(http_method) = 0, http_method,
				grouping(response_status_code) = 0, response_status_code,
				grouping(status_code_string) = 0, status_code_string,
				''
			) as value,
			count() as cnt
		FROM optikk.spans_root ` + prewhere + ` ` + where + `
		GROUP BY GROUPING SETS (
			(service),
			(name),
			(http_method),
			(response_status_code),
			(status_code_string)
		)
		HAVING value != ''
		ORDER BY dim, cnt DESC, value ASC
		LIMIT 20 BY dim`

	var rows []facetDimRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "facets.QueryFacets", &rows, query, c.Args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) QueryTrend(ctx context.Context, req TrendRequest) ([]trendRow, error) {
	c := spanfilter.TraceClauses(req.Filters)
	prefix, prewhere, where := buildScanClauses(c)
	grainSQL := timebucket.DisplayGrainSQL(req.EndMs - req.StartMs)
	query := prefix + `SELECT ` + grainSQL + ` AS time_bucket, count() AS total, countIf(trace_id IN ` + spanfilter.ErrorTraceIDs + `) AS errors FROM optikk.spans_root ` + prewhere + ` ` + where + ` GROUP BY time_bucket ORDER BY time_bucket ASC`

	var rows []trendRow
	if err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "trend.QueryTrend", &rows, query, c.Args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *Repository) SuggestScalar(ctx context.Context, tenantID, startMs, endMs int64, field, prefix string, limit int) ([]suggestionRow, error) {
	column := scalarFieldExpr(field)
	table, count := timebucket.SpanStatsRollup(startMs, endMs), "sum(request_count)"
	switch field {
	case "operation":
		column = "span_name"
	case "http_status":
		table, count = "optikk.spans", "count()"
	}
	var rows []suggestionRow
	err := dbutil.SelectCH(dbutil.DashboardCtx(ctx), r.db, "suggest.SuggestScalar", &rows,
		suggestQuery(table, column, count, ""), suggestArgs(tenantID, startMs, endMs, prefix, limit)...)
	return rows, err
}

// rollupColumns are the promoted span columns span_stats also keeps.
var rollupColumns = map[string]bool{
	"service": true, "service_version": true, "environment": true, "host": true, "pod": true,
	"http_route": true, "http_method": true, "db_system": true, "db_name": true,
}

// attrScanCap bounds the attributes-map scan: suggestions are best effort,
// so a partial scan beats an unbounded one.
const attrScanCap = `
		SETTINGS max_rows_to_read = 500000, read_overflow_mode = 'break'`

// SuggestAttribute suggests values of a span attribute. Promoted keys read
// their column (from the rollup when it keeps one); other keys scan the
// attributes map, capped by attrScanCap.
func (r *Repository) SuggestAttribute(ctx context.Context, tenantID, startMs, endMs int64, attrKey, prefix string, limit int) ([]suggestionRow, error) {
	key := strings.TrimPrefix(attrKey, "@")
	args := suggestArgs(tenantID, startMs, endMs, prefix, limit)
	var query string
	col, promoted := spanfilter.PromotedColumn(key)
	switch {
	case promoted && rollupColumns[col]:
		query = suggestQuery(timebucket.SpanStatsRollup(startMs, endMs), col, "sum(request_count)", "")
	case promoted:
		query = suggestQuery("optikk.spans", col, "count()", "")
	default:
		query = suggestQuery("optikk.spans", "attributes[@attrKey]", "count()", attrScanCap)
		args = append(args, clickhouse.Named("attrKey", key))
	}
	var rows []suggestionRow
	err := dbutil.SelectCH(dbutil.DashboardCtx(ctx), r.db, "suggest.SuggestAttribute", &rows, query, args...)
	return rows, err
}

// suggestQuery ranks the non-empty values of column in table by count,
// optionally matching @prefix anywhere in the value.
func suggestQuery(table, column, count, settings string) string {
	return `
		SELECT ` + column + ` AS value, ` + count + ` AS count
		FROM ` + table + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @startMs AND timestamp < @endMs
		WHERE value != ''
		  AND (length(@prefix) = 0 OR positionCaseInsensitive(value, @prefix) > 0)
		GROUP BY value
		ORDER BY count DESC, value ASC
		LIMIT @limit` + settings
}

func suggestArgs(tenantID, startMs, endMs int64, prefix string, limit int) []any {
	return []any{
		clickhouse.Named("tenantID", uint32(tenantID)),
		chargs.Millis("startMs", startMs),
		chargs.Millis("endMs", endMs),
		clickhouse.Named("prefix", prefix),
		clickhouse.Named("limit", uint64(limit)),
	}
}

func scalarFieldExpr(field string) string {
	switch field {
	case "service":
		return "service"
	case "operation":
		return "name"
	case "http_method":
		return "http_method"
	case "http_status":
		return "response_status_code"
	case "status":
		return "status_code_string"
	case "environment":
		return "environment"
	default:
		return "''"
	}
}
