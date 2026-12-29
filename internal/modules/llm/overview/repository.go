package overview

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/llm/shared"
	"github.com/optikklabs/query/internal/modules/llm/shared/pricing"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

const llmCallCond = "gen_ai_operation = 'chat' AND gen_ai_request_model != ''"

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ModelUsage(ctx context.Context, tenantID, startMs, endMs int64) ([]modelUsageRow, error) {
	query := `
		SELECT gen_ai_request_model AS model,
		       argMaxIf(gen_ai_system, (timestamp, gen_ai_system), gen_ai_system != '') AS vendor,
		       sum(span_count)      AS llm_calls,
		       sum(error_count)     AS error_count,
		       sum(input_tokens)    AS in_tokens,
		       sum(output_tokens)   AS out_tokens,
		       quantilesTDigestMerge(0.5, 0.95, 0.99)(latency_state) AS qs,
		       ` + pricing.RollupCostSQL + ` AS cost
		FROM ` + shared.RollupTable + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE gen_ai_request_model != ''
		GROUP BY model
		ORDER BY cost DESC, llm_calls DESC, model ASC`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs), pricing.Args()...)
	var rows []modelUsageRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.ModelUsage", &rows, query, args...)
	return rows, err
}

func (r *Repository) ModelTraceStats(ctx context.Context, tenantID, startMs, endMs int64) ([]modelTraceStatsRow, error) {
	query := `
		SELECT gen_ai_request_model AS model,
		       uniqExact(trace_id) AS traces,
		       sum(gen_ai_output_tokens) / nullIf(sum(duration_nano) / 1e9, 0) AS tok_per_sec
		FROM optikk.llm_spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE gen_ai_request_model != ''
		GROUP BY model`
	var rows []modelTraceStatsRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.ModelTraceStats", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) OverviewWindows(ctx context.Context, tenantID, startMs, endMs int64) ([]overviewWindowRow, error) {
	query := `
		SELECT if(timestamp >= @start, 1, 0) AS is_current,
		       sumIf(span_count, ` + llmCallCond + `) AS llm_spans,
		       sumIf(span_count, gen_ai_operation = 'tool') AS tool_spans,
		       sumIf(span_count, gen_ai_operation = 'agent') AS agent_spans,
		       sum(span_count)    AS total_spans,
		       sum(error_count)   AS error_spans,
		       sum(input_tokens)  AS in_tokens,
		       sum(output_tokens) AS out_tokens,
		       quantilesTDigestMergeIf(0.5, 0.95, 0.99)(latency_state, ` + llmCallCond + `) AS qs,
		       quantilesTDigestMergeIf(0.5, 0.95, 0.99)(latency_state, gen_ai_operation = 'agent') AS agent_qs,
		       ` + pricing.RollupCostSQL + ` AS cost,
		       ` + pricing.KnownRollupCostSQL + ` AS known_cost,
		       ` + pricing.UnpricedRollupSQL + ` AS unpriced_rows
		FROM ` + shared.RollupTable + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @prevStart AND timestamp < @end
		GROUP BY is_current`
	args := append(overviewArgs(tenantID, startMs, endMs), pricing.Args()...)
	var rows []overviewWindowRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.OverviewWindows", &rows, query, args...)
	return rows, err
}

func (r *Repository) OverviewSeries(ctx context.Context, tenantID, startMs, endMs int64) ([]overviewSeriesRow, error) {
	query := `
		SELECT ` + timebucket.DisplayGrainSQL(endMs-startMs) + ` AS bucket_at,
		       sumIf(span_count, ` + llmCallCond + `) AS llm_spans,
		       sumIf(span_count, gen_ai_operation = 'tool') AS tool_spans,
		       sumIf(span_count, gen_ai_operation = 'agent') AS agent_spans,
		       sum(span_count)    AS total_spans,
		       sum(error_count)   AS error_spans,
		       sum(input_tokens)  AS in_tokens,
		       sum(output_tokens) AS out_tokens,
		       quantilesTDigestMergeIf(0.5, 0.95, 0.99)(latency_state, ` + llmCallCond + `) AS qs,
		       quantilesTDigestMergeIf(0.5, 0.95, 0.99)(latency_state, gen_ai_operation = 'agent') AS agent_qs,
		       ` + pricing.RollupCostSQL + ` AS cost
		FROM ` + shared.RollupTable + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		GROUP BY bucket_at
		ORDER BY bucket_at ASC`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs), pricing.Args()...)
	var rows []overviewSeriesRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.OverviewSeries", &rows, query, args...)
	return rows, err
}

func (r *Repository) TraceCounts(ctx context.Context, tenantID, startMs, endMs int64) ([]traceCountRow, error) {
	query := `
		SELECT if(timestamp >= @start, 1, 0) AS is_current,
		       uniqExact(trace_id) AS traces
		FROM optikk.llm_spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @prevStart AND timestamp < @end
		GROUP BY is_current`
	var rows []traceCountRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.TraceCounts", &rows, query,
		overviewArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func overviewArgs(tenantID, startMs, endMs int64) []any {
	prevStartMs := startMs - (endMs - startMs)
	return append(chargs.RangeArgs(tenantID, startMs, endMs),
		chargs.Millis("prevStart", prevStartMs))
}
