package spandetail

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/traces/detail/shared"
	"github.com/optikklabs/query/internal/shared/chargs"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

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
		shared.BoundedTraceArgs(tenantID, traceID, startMs, endMs)...,
	)
	return rows, err
}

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
	args := append(shared.BoundedTraceArgs(tenantID, traceID, startMs, endMs), clickhouse.Named("spanID", spanID))
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetSpanAttributes", &row, query, args...)
	return row, err
}

func (r *Repository) GetRelatedTraces(ctx context.Context, tenantID int64, serviceName, operationName string, startMs, endMs int64, excludeTraceID string, limit int) ([]RelatedTrace, error) {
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
	var rows []RelatedTrace
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "detail.GetRelatedTraces", &rows, query, args...)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []RelatedTrace{}, nil
	}
	return rows, nil
}
