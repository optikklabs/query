package insights

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/llm/shared"
	"github.com/optikklabs/query/internal/modules/llm/shared/pricing"
	"github.com/optikklabs/query/internal/shared/chargs"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

func (r *Repository) OperationBreakdown(ctx context.Context, tenantID, startMs, endMs int64) ([]operationRow, error) {
	query := `
		SELECT gen_ai_operation AS operation,
		       gen_ai_system    AS vendor,
		       sum(span_count)  AS calls,
		       sum(error_count) AS error_count,
		       sum(input_tokens) AS in_tokens,
		       sum(output_tokens) AS out_tokens,
		       quantilesTDigestMerge(0.5, 0.95, 0.99)(latency_state) AS qs
		FROM ` + shared.RollupTable + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		GROUP BY operation, vendor
		ORDER BY calls DESC`
	var rows []operationRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.Operations", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) ToolInsights(ctx context.Context, tenantID, startMs, endMs int64) ([]toolInsightRow, error) {
	query := `
		SELECT if(attributes['gen_ai.tool.name'] != '', attributes['gen_ai.tool.name'], name) AS tool_name,
		       service,
		       count() AS calls,
		       countIf(has_error) AS error_count,
		       quantilesTDigest(0.5, 0.95)(duration_nano / 1e6) AS qs,
		       toUInt64(round(avg(length(if(attributes['gen_ai.tool.call.result'] != '', attributes['gen_ai.tool.call.result'], gen_ai_completion))))) AS avg_result_bytes
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE is_gen_ai AND (gen_ai_operation = 'tool' OR attributes['gen_ai.tool.name'] != '')
		GROUP BY tool_name, service
		ORDER BY calls DESC
		LIMIT 25`
	var rows []toolInsightRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.Tools", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) AgentInsights(ctx context.Context, tenantID, startMs, endMs int64) ([]agentInsightRow, error) {
	query := `
		SELECT attributes['gen_ai.agent.name'] AS agent_name,
		       uniqExact(trace_id) AS runs,
		       countIf(has_error) AS error_count,
		       quantilesTDigest(0.5, 0.95, 0.99)(duration_nano / 1e6) AS qs,
		       anyIf(attributes['gen_ai.workflow.nodes'], attributes['gen_ai.workflow.nodes'] != '') AS nodes_raw,
		       anyIf(attributes['gen_ai.workflow.edges'], attributes['gen_ai.workflow.edges'] != '') AS edges_raw
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE is_gen_ai AND attributes['gen_ai.agent.name'] != ''
		GROUP BY agent_name
		ORDER BY runs DESC
		LIMIT 20`
	var rows []agentInsightRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.Agents", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) FinishReasons(ctx context.Context, tenantID, startMs, endMs int64) ([]finishReasonScanRow, error) {
	query := `
		SELECT attributes['gen_ai.response.finish_reasons'] AS raw_reason,
		       count() AS cnt,
		       avg(gen_ai_input_tokens) AS avg_in,
		       avg(gen_ai_output_tokens) AS avg_out
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE is_gen_ai AND attributes['gen_ai.response.finish_reasons'] != ''
		GROUP BY raw_reason
		ORDER BY cnt DESC
		LIMIT 15`
	var rows []finishReasonScanRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.FinishReasons", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) StepInsights(ctx context.Context, tenantID, startMs, endMs int64) ([]stepInsightRow, error) {
	query := `
		SELECT toUInt32OrZero(attributes['traceloop.association.properties.langgraph_step']) AS step,
		       count() AS calls,
		       avg(gen_ai_input_tokens) AS avg_in,
		       avg(gen_ai_output_tokens) AS avg_out,
		       avg(duration_nano) / 1e6 AS avg_ms,
		       avg(gen_ai_output_tokens / nullIf(duration_nano / 1e9, 0)) AS avg_tok_per_sec
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE is_gen_ai
		  AND gen_ai_operation = 'chat'
		  AND toUInt32OrZero(attributes['traceloop.association.properties.langgraph_step']) > 0
		GROUP BY step
		ORDER BY step ASC
		LIMIT 20`
	var rows []stepInsightRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.Steps", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) LoopSummary(ctx context.Context, tenantID, startMs, endMs int64) (loopSummaryRow, error) {
	query := `
		SELECT count() AS total_traces,
		       if(count() = 0, 0., avg(llm_calls)) AS avg_llm_calls,
		       if(count() = 0, NULL, quantile(0.95)(llm_calls)) AS p95_llm_calls,
		       if(count() = 0, toUInt64(0), max(llm_calls)) AS max_llm_calls,
		       if(count() = 0, 0., avg(tool_calls)) AS avg_tool_calls,
		       uniqExactIf(first_prompt, first_prompt != '') AS unique_prompts
		FROM (
			SELECT trace_id,
			       countIf(gen_ai_operation = 'chat' AND gen_ai_request_model != '') AS llm_calls,
			       countIf(gen_ai_operation = 'tool') AS tool_calls,
			       argMinIf(prompt_preview, (timestamp, span_id), gen_ai_operation = 'chat' AND prompt_preview != '') AS first_prompt
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
		)`
	var row loopSummaryRow
	err := dbutil.QueryRowCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.LoopSummary", &row, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return row, err
}

func (r *Repository) CallsHistogram(ctx context.Context, tenantID, startMs, endMs int64) ([]callsBucketRow, error) {
	query := `
		SELECT multiIf(
		           llm_calls <= 1, '1',
		           llm_calls = 2, '2',
		           llm_calls = 3, '3',
		           llm_calls <= 5, '4-5',
		           '6+'
		       ) AS bucket,
		       multiIf(
		           llm_calls <= 1, toUInt8(1),
		           llm_calls = 2, toUInt8(2),
		           llm_calls = 3, toUInt8(3),
		           llm_calls <= 5, toUInt8(4),
		           toUInt8(5)
		       ) AS ord,
		       count() AS traces
		FROM (
			SELECT trace_id,
			       countIf(gen_ai_operation = 'chat' AND gen_ai_request_model != '') AS llm_calls
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
			HAVING llm_calls > 0
		)
		GROUP BY bucket, ord
		ORDER BY ord ASC`
	var rows []callsBucketRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.CallsHistogram", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) TopPrompts(ctx context.Context, tenantID, startMs, endMs int64) ([]promptInsightRow, error) {
	query := `
		SELECT first_prompt AS prompt_preview,
		       count() AS traces,
		       avg(in_tokens) AS avg_in,
		       avg(out_tokens) AS avg_out,
		       if(countIf(cost_null > 0) > 0, NULL, sum(known_cost)) AS total_cost,
		       avg(trace_ms) AS avg_ms,
		       countIf(has_err > 0) AS error_traces
		FROM (
			SELECT trace_id,
			       argMinIf(prompt_preview, (timestamp, span_id), gen_ai_operation = 'chat' AND prompt_preview != '') AS first_prompt,
			       sum(gen_ai_input_tokens) AS in_tokens,
			       sum(gen_ai_output_tokens) AS out_tokens,
			       ` + pricing.KnownSpanCostSQL + ` AS known_cost,
			       ` + pricing.UnpricedSpanCountSQL + ` AS cost_null,
			       max(duration_nano) / 1e6 AS trace_ms,
			       countIf(has_error) AS has_err
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
			HAVING first_prompt != ''
		)
		GROUP BY first_prompt
		ORDER BY traces DESC, total_cost DESC
		LIMIT 10`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs), pricing.Args()...)
	var rows []promptInsightRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.TopPrompts", &rows, query, args...)
	return rows, err
}

func (r *Repository) LatencySplit(ctx context.Context, tenantID, startMs, endMs int64) (latencySplitRow, error) {
	query := `
		SELECT count() AS traces,
		       if(count() = 0, 0., avg(trace_ms)) AS avg_trace_ms,
		       if(count() = 0, 0., avg(llm_ms)) AS avg_llm_ms,
		       if(count() = 0, 0., avg(tool_ms)) AS avg_tool_ms
		FROM (
			SELECT trace_id,
			       max(duration_nano) / 1e6 AS trace_ms,
			       sumIf(duration_nano, gen_ai_operation = 'chat' AND gen_ai_request_model != '') / 1e6 AS llm_ms,
			       sumIf(duration_nano, gen_ai_operation = 'tool') / 1e6 AS tool_ms
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
		)`
	var row latencySplitRow
	err := dbutil.QueryRowCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.LatencySplit", &row, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return row, err
}

func (r *Repository) FeatureFlagInsights(ctx context.Context, tenantID, startMs, endMs int64) ([]featureFlagRow, error) {
	query := `
		SELECT f.flag_key,
		       f.variant,
		       count() AS traces,
		       avg(t.trace_ms) AS avg_ms,
		       avg(t.tokens) AS avg_tokens,
		       countIf(t.has_err > 0) AS error_traces
		FROM (
			SELECT trace_id,
			       ev.3['feature_flag.key'] AS flag_key,
			       if(ev.3['feature_flag.result.variant'] != '', ev.3['feature_flag.result.variant'], ev.3['feature_flag.result.value']) AS variant
			FROM optikk.spans
			ARRAY JOIN events AS ev
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			WHERE is_gen_ai AND ev.1 = 'feature_flag.evaluation' AND ev.3['feature_flag.key'] != ''
			GROUP BY trace_id, flag_key, variant
		) AS f
		INNER JOIN (
			SELECT trace_id,
			       max(duration_nano) / 1e6 AS trace_ms,
			       sum(gen_ai_input_tokens + gen_ai_output_tokens) AS tokens,
			       countIf(has_error) AS has_err
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
		) AS t ON f.trace_id = t.trace_id
		GROUP BY f.flag_key, f.variant
		ORDER BY traces DESC, f.flag_key ASC, f.variant ASC
		LIMIT 20`
	var rows []featureFlagRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.FeatureFlags", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) ModelDrift(ctx context.Context, tenantID, startMs, endMs int64) ([]modelDriftRow, error) {
	query := `
		SELECT gen_ai_request_model AS req_model,
		       gen_ai_response_model AS resp_model,
		       count() AS calls
		FROM optikk.spans
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
		WHERE is_gen_ai
		  AND gen_ai_request_model != ''
		  AND gen_ai_response_model != ''
		  AND gen_ai_request_model != gen_ai_response_model
		GROUP BY req_model, resp_model
		ORDER BY calls DESC
		LIMIT 20`
	var rows []modelDriftRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.ModelDrift", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...)
	return rows, err
}

func (r *Repository) TopIdentities(ctx context.Context, tenantID, startMs, endMs int64, col string) ([]identityRow, error) {
	query := `
		SELECT id,
		       count() AS traces,
		       sum(tokens) AS tokens,
		       if(countIf(cost_null > 0) > 0, NULL, sum(known_cost)) AS cost,
		       countIf(has_err > 0) AS error_traces,
		       avg(trace_ms) AS avg_ms
		FROM (
			SELECT trace_id,
			       argMinIf(` + col + `, (timestamp, span_id), ` + col + ` != '') AS id,
			       sum(gen_ai_input_tokens + gen_ai_output_tokens) AS tokens,
			       ` + pricing.KnownSpanCostSQL + ` AS known_cost,
			       ` + pricing.UnpricedSpanCountSQL + ` AS cost_null,
			       countIf(has_error) AS has_err,
			       max(duration_nano) / 1e6 AS trace_ms
			FROM optikk.llm_spans
			PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end
			GROUP BY trace_id
			HAVING id != ''
		)
		GROUP BY id
		ORDER BY tokens DESC, traces DESC
		LIMIT 10`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs), pricing.Args()...)
	var rows []identityRow
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "llm.insights.Identity."+col, &rows, query, args...)
	return rows, err
}
