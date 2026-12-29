package tracedetail

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/traces/detail/shared"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

type TraceSpanRow struct {
	SpanID           string    `ch:"span_id"`
	ParentSpanID     string    `ch:"parent_span_id"`
	TraceID          string    `ch:"trace_id"`
	ServiceName      string    `ch:"service"`
	OperationName    string    `ch:"name"`
	KindString       string    `ch:"kind_string"`
	StatusCode       string    `ch:"status_code_string"`
	StatusMessage    string    `ch:"status_message"`
	HTTPMethod       string    `ch:"http_method"`
	HTTPStatusCode   *uint16   `ch:"http_status_code"`
	ExceptionType    string    `ch:"exception_type"`
	ExceptionMessage string    `ch:"exception_message"`
	HasError         bool      `ch:"has_error"`
	DurationNs       uint64    `ch:"duration_nano"`
	Timestamp        time.Time `ch:"timestamp"`
}

func (r *TraceSpanRow) DurationMs() float64 {
	return float64(r.DurationNs) / 1_000_000.0
}

type TraceSummaryRow struct {
	TraceID        string    `ch:"trace_id"`
	StartTime      time.Time `ch:"start_time"`
	EndTime        time.Time `ch:"end_time"`
	RootService    string    `ch:"root_service"`
	RootOperation  string    `ch:"root_operation"`
	RootStatus     string    `ch:"root_status"`
	RootHTTPMethod string    `ch:"root_http_method"`
	RootHTTPStatus string    `ch:"root_http_status"`
	SpanCount      uint64    `ch:"span_count"`
	ErrorCount     uint64    `ch:"error_count"`
	HasError       bool      `ch:"trace_has_error"`
	ServiceSet     []string  `ch:"service_set"`
	RootMissing    bool      `ch:"root_missing"`
}

func (r *Repository) ListTraceSpanRows(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64) ([]TraceSpanRow, error) {
	const query = `
		SELECT span_id,
		       parent_span_id,
		       trace_id,
		       service,
		       name,
		       kind_string,
		       status_code_string,
		       status_message,
		       http_method,
		       toUInt16OrNull(response_status_code) AS http_status_code,
		       exception_type,
		       exception_message,
		       is_error = 1 AS has_error,
		       duration_nano,
		       timestamp
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND trace_id = @traceID
		ORDER BY timestamp ASC, span_id ASC`
	var rows []TraceSpanRow
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "detail.ListTraceSpanRows", &rows, query,
		shared.BoundedTraceArgs(tenantID, traceID, startMs, endMs)...,
	)
	return rows, err
}

func (r *Repository) GetTraceSummary(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64) (TraceSummaryRow, error) {
	const query = `
		SELECT trace_id,
		       min(timestamp)                                            AS start_time,
		       max(timestamp + toIntervalNanosecond(duration_nano))      AS end_time,
		       if(root_missing, argMin(service, (timestamp, span_id)), argMinIf(service, (timestamp, span_id), is_root = 1))                           AS root_service,
		       if(root_missing, argMin(name, (timestamp, span_id)), argMinIf(name, (timestamp, span_id), is_root = 1))                                AS root_operation,
		       if(root_missing, argMin(status_code_string, (timestamp, span_id)), argMinIf(status_code_string, (timestamp, span_id), is_root = 1))    AS root_status,
		       if(root_missing, argMin(http_method, (timestamp, span_id)), argMinIf(http_method, (timestamp, span_id), is_root = 1))                   AS root_http_method,
		       if(root_missing, argMin(response_status_code, (timestamp, span_id)), argMinIf(response_status_code, (timestamp, span_id), is_root = 1)) AS root_http_status,
		       count()                                                   AS span_count,
		       countIf(is_error = 1)                                     AS error_count,
		       error_count > 0                                           AS trace_has_error,
		       groupUniqArray(service)                                   AS service_set,
		       countIf(is_root = 1) = 0                                  AS root_missing
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND trace_id = @traceID
		GROUP BY trace_id
		LIMIT 1`
	var res TraceSummaryRow
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetTraceSummary", &res, query, shared.BoundedTraceArgs(tenantID, traceID, startMs, endMs)...)
	return res, err
}
