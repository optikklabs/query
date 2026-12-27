package repository

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/traces/detail/models"
	"github.com/optikklabs/query/internal/shared/chargs"
)

type SpanEventTuple struct {
	Name         string            `ch:"name"`
	TimeUnixNano uint64            `ch:"time_unix_nano"`
	Attributes   map[string]string `ch:"attributes"`
}

type SpanLinkTuple struct {
	TraceID    string            `ch:"trace_id"`
	SpanID     string            `ch:"span_id"`
	TraceState string            `ch:"trace_state"`
	Attributes map[string]string `ch:"attributes"`
}

type SpanEventCombinedRow struct {
	SpanID              string           `ch:"span_id"`
	TraceID             string           `ch:"trace_id"`
	Timestamp           time.Time        `ch:"timestamp"`
	Events              []SpanEventTuple `ch:"events"`
	ExceptionType       string           `ch:"exception_type"`
	ExceptionMessage    string           `ch:"exception_message"`
	ExceptionStacktrace string           `ch:"exception_stacktrace"`
}

type SpanAttributeRow struct {
	SpanID              string            `ch:"span_id"`
	TraceID             string            `ch:"trace_id"`
	OperationName       string            `ch:"operation_name"`
	ServiceName         string            `ch:"service"`
	ServiceVersion      string            `ch:"service_version"`
	Environment         string            `ch:"environment"`
	Host                string            `ch:"host"`
	Pod                 string            `ch:"pod"`
	Attributes          map[string]string `ch:"attributes"`
	ExceptionType       string            `ch:"exception_type"`
	ExceptionMessage    string            `ch:"exception_message"`
	ExceptionStacktrace string            `ch:"exception_stacktrace"`
	DBSystem            string            `ch:"db_system"`
	DBName              string            `ch:"db_name"`
	DBStatement         string            `ch:"db_statement"`
	DBStatementNorm     string            `ch:"db_statement_normalized"`
	Links               []SpanLinkTuple   `ch:"links"`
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

func (r *Repository) GetSpanEvents(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64) ([]SpanEventCombinedRow, error) {
	const query = `
		SELECT span_id, trace_id, timestamp, events,
		       exception_type, exception_message, exception_stacktrace
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND trace_id = @traceID
		WHERE NOT empty(events) OR NOT empty(exception_type)`
	var rows []SpanEventCombinedRow
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetSpanEvents", &rows, query,
		boundedTraceArgs(tenantID, traceID, startMs, endMs)...,
	)
	return rows, err
}

// GetSpanAttributes returns the span, or sql.ErrNoRows.
func (r *Repository) GetSpanAttributes(ctx context.Context, tenantID int64, traceID, spanID string, startMs, endMs int64) (SpanAttributeRow, error) {
	const query = `
		SELECT span_id, trace_id, name AS operation_name, service,
		       service_version, environment, host, pod,
		       attributes,
		       exception_type, exception_message, exception_stacktrace,
		       db_system, db_name, db_statement, db_statement_normalized,
		       links
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND trace_id = @traceID
		     AND span_id  = @spanID
		LIMIT 1`
	var row SpanAttributeRow
	args := append(boundedTraceArgs(tenantID, traceID, startMs, endMs), clickhouse.Named("spanID", spanID))
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetSpanAttributes", &row, query, args...)
	return row, err
}

func (r *Repository) GetRelatedTraces(ctx context.Context, tenantID int64, serviceName, operationName string, startMs, endMs int64, excludeTraceID string, limit int) ([]models.RelatedTrace, error) {
	const query = `
		SELECT span_id,
		       trace_id,
		       name                       AS operation_name,
		       service,
		       duration_nano / 1000000.0  AS duration_ms,
		       status_code_string         AS status,
		       timestamp                  AS start_time
		FROM optikk.spans_root
		PREWHERE tenant_id      = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND service      = @serviceName
		     AND name         = @operationName
		WHERE trace_id != @excludeTraceID
		ORDER BY timestamp DESC, span_id DESC
		LIMIT @limit`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("serviceName", serviceName),
		clickhouse.Named("operationName", operationName),
		clickhouse.Named("excludeTraceID", excludeTraceID),
		clickhouse.Named("limit", limit),
	)
	var rows []models.RelatedTrace
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetRelatedTraces", &rows, query, args...)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []models.RelatedTrace{}, nil
	}
	return rows, nil
}

// GetTraceSummary returns the trace's summary, or sql.ErrNoRows when it has
// no spans in the window.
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
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetTraceSummary", &res, query, boundedTraceArgs(tenantID, traceID, startMs, endMs)...)
	return res, err
}
