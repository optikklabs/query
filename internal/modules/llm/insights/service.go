package insights

import (
	"context"
	"encoding/json"
	"math"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/modules/llm/shared"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Insights(ctx context.Context, tenantID, startMs, endMs int64) (InsightsResponse, error) {
	var (
		ops         []operationRow
		tools       []toolInsightRow
		agents      []agentInsightRow
		finishes    []finishReasonScanRow
		steps       []stepInsightRow
		loop        loopSummaryRow
		hist        []callsBucketRow
		prompts     []promptInsightRow
		split       latencySplitRow
		flags       []featureFlagRow
		drift       []modelDriftRow
		topUsers    []identityRow
		topSessions []identityRow
	)

	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		ops, err = s.repo.OperationBreakdown(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights operations", err)
	})
	g.Go(func() error {
		var err error
		tools, err = s.repo.ToolInsights(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights tools", err)
	})
	g.Go(func() error {
		var err error
		agents, err = s.repo.AgentInsights(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights agents", err)
	})
	g.Go(func() error {
		var err error
		finishes, err = s.repo.FinishReasons(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights finish reasons", err)
	})
	g.Go(func() error {
		var err error
		steps, err = s.repo.StepInsights(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights steps", err)
	})
	g.Go(func() error {
		var err error
		loop, err = s.repo.LoopSummary(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights loop summary", err)
	})
	g.Go(func() error {
		var err error
		hist, err = s.repo.CallsHistogram(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights calls histogram", err)
	})
	g.Go(func() error {
		var err error
		prompts, err = s.repo.TopPrompts(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights top prompts", err)
	})
	g.Go(func() error {
		var err error
		split, err = s.repo.LatencySplit(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights latency split", err)
	})
	g.Go(func() error {
		var err error
		flags, err = s.repo.FeatureFlagInsights(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights feature flags", err)
	})
	g.Go(func() error {
		var err error
		drift, err = s.repo.ModelDrift(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("insights model drift", err)
	})
	g.Go(func() error {
		var err error
		topUsers, err = s.repo.TopIdentities(groupCtx, tenantID, startMs, endMs, "llm_user_id")
		return shared.WrapLLMError("insights top users", err)
	})
	g.Go(func() error {
		var err error
		topSessions, err = s.repo.TopIdentities(groupCtx, tenantID, startMs, endMs, "llm_session_id")
		return shared.WrapLLMError("insights top sessions", err)
	})
	if err := g.Wait(); err != nil {
		return InsightsResponse{}, err
	}

	outOps, err := mapOperations(ops)
	if err != nil {
		return InsightsResponse{}, err
	}
	outTools, err := mapTools(tools)
	if err != nil {
		return InsightsResponse{}, err
	}
	outAgents, err := mapAgents(agents)
	if err != nil {
		return InsightsResponse{}, err
	}

	otherMs := math.Max(0, split.AvgTraceMs-split.AvgLlmMs-split.AvgToolMs)

	return InsightsResponse{
		Operations:     nullable.OrEmpty(outOps),
		Tools:          nullable.OrEmpty(outTools),
		Agents:         nullable.OrEmpty(outAgents),
		FinishReasons:  mapFinishReasons(finishes),
		Steps:          mapSteps(steps),
		LoopSummary:    mapLoopSummary(loop),
		CallsHistogram: mapCallsHistogram(hist),
		TopPrompts:     mapTopPrompts(prompts),
		LatencySplit: LatencySplit{
			Traces:     split.Traces,
			AvgTraceMs: sanitizeFloat(split.AvgTraceMs),
			AvgLlmMs:   sanitizeFloat(split.AvgLlmMs),
			AvgToolMs:  sanitizeFloat(split.AvgToolMs),
			AvgOtherMs: sanitizeFloat(otherMs),
		},
		FeatureFlags: mapFeatureFlags(flags),
		ModelDrift:   mapModelDrift(drift),
		TopUsers:     mapIdentities(topUsers),
		TopSessions:  mapIdentities(topSessions),
	}, nil
}

func sanitizeFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func parseStringSliceAttr(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var out []string
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			return out
		}
	}
	return []string{raw}
}

func normalizeFinishReason(raw string) string {
	items := parseStringSliceAttr(raw)
	if len(items) == 0 {
		return "unknown"
	}
	return strings.Join(items, ", ")
}

func mapOperations(rows []operationRow) ([]OperationBreakdown, error) {
	out := make([]OperationBreakdown, len(rows))
	for i, r := range rows {
		has := r.Calls > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, has, "llm.insights.op.p50")
		if err != nil {
			return nil, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, has, "llm.insights.op.p95")
		if err != nil {
			return nil, err
		}
		p99, err := spanstats.FiniteQuantile(r.QS, 2, has, "llm.insights.op.p99")
		if err != nil {
			return nil, err
		}
		out[i] = OperationBreakdown{
			Operation:    r.Operation,
			Vendor:       r.Vendor,
			Calls:        r.Calls,
			ErrorCount:   r.ErrorCount,
			ErrorRate:    metrics.Percentage(r.ErrorCount, r.Calls),
			InputTokens:  r.InputTokens,
			OutputTokens: r.OutputTokens,
			P50Ms:        p50,
			P95Ms:        p95,
			P99Ms:        p99,
		}
	}
	return out, nil
}

func mapTools(rows []toolInsightRow) ([]ToolInsight, error) {
	out := make([]ToolInsight, len(rows))
	for i, r := range rows {
		has := r.Calls > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, has, "llm.insights.tool.p50")
		if err != nil {
			return nil, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, has, "llm.insights.tool.p95")
		if err != nil {
			return nil, err
		}
		out[i] = ToolInsight{
			ToolName:       r.ToolName,
			Service:        r.Service,
			Calls:          r.Calls,
			ErrorCount:     r.ErrorCount,
			ErrorRate:      metrics.Percentage(r.ErrorCount, r.Calls),
			P50Ms:          p50,
			P95Ms:          p95,
			AvgResultBytes: r.AvgResultBytes,
		}
	}
	return out, nil
}

func mapAgents(rows []agentInsightRow) ([]AgentInsight, error) {
	out := make([]AgentInsight, len(rows))
	for i, r := range rows {
		has := r.Runs > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, has, "llm.insights.agent.p50")
		if err != nil {
			return nil, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, has, "llm.insights.agent.p95")
		if err != nil {
			return nil, err
		}
		p99, err := spanstats.FiniteQuantile(r.QS, 2, has, "llm.insights.agent.p99")
		if err != nil {
			return nil, err
		}
		out[i] = AgentInsight{
			AgentName:  r.AgentName,
			Runs:       r.Runs,
			ErrorCount: r.ErrorCount,
			P50Ms:      p50,
			P95Ms:      p95,
			P99Ms:      p99,
			Nodes:      parseStringSliceAttr(r.NodesRaw),
			Edges:      parseStringSliceAttr(r.EdgesRaw),
		}
	}
	return out, nil
}

func mapFinishReasons(rows []finishReasonScanRow) []FinishReasonRow {
	out := make([]FinishReasonRow, len(rows))
	for i, r := range rows {
		out[i] = FinishReasonRow{
			Reason:          normalizeFinishReason(r.RawReason),
			Count:           r.Count,
			AvgInputTokens:  sanitizeFloat(r.AvgInputTokens),
			AvgOutputTokens: sanitizeFloat(r.AvgOutputTokens),
		}
	}
	return out
}

func mapSteps(rows []stepInsightRow) []StepInsight {
	out := make([]StepInsight, len(rows))
	for i, r := range rows {
		out[i] = StepInsight{
			Step:            r.Step,
			Calls:           r.Calls,
			AvgInputTokens:  sanitizeFloat(r.AvgInputTokens),
			AvgOutputTokens: sanitizeFloat(r.AvgOutputTokens),
			AvgDurationMs:   sanitizeFloat(r.AvgDurationMs),
			AvgTokensPerSec: shared.FinitePtr(r.AvgTokensPerSec),
		}
	}
	return out
}

func mapLoopSummary(r loopSummaryRow) LoopSummary {
	return LoopSummary{
		TotalTraces:          r.TotalTraces,
		AvgLlmCallsPerTrace:  sanitizeFloat(r.AvgLlmCallsPerTrace),
		P95LlmCallsPerTrace:  shared.FinitePtr(r.P95LlmCallsPerTrace),
		MaxLlmCallsPerTrace:  r.MaxLlmCallsPerTrace,
		AvgToolCallsPerTrace: sanitizeFloat(r.AvgToolCallsPerTrace),
		UniquePrompts:        r.UniquePrompts,
	}
}

func mapCallsHistogram(rows []callsBucketRow) []CallsBucket {
	out := make([]CallsBucket, len(rows))
	for i, r := range rows {
		out[i] = CallsBucket{Bucket: r.Bucket, Traces: r.Traces}
	}
	return out
}

func mapTopPrompts(rows []promptInsightRow) []PromptInsight {
	out := make([]PromptInsight, len(rows))
	for i, r := range rows {
		out[i] = PromptInsight{
			PromptPreview:   r.PromptPreview,
			Traces:          r.Traces,
			AvgInputTokens:  sanitizeFloat(r.AvgInputTokens),
			AvgOutputTokens: sanitizeFloat(r.AvgOutputTokens),
			TotalCost:       shared.FinitePtr(r.TotalCost),
			AvgDurationMs:   sanitizeFloat(r.AvgDurationMs),
			ErrorRate:       metrics.Percentage(r.ErrorTraces, r.Traces),
		}
	}
	return out
}

func mapFeatureFlags(rows []featureFlagRow) []FeatureFlagInsight {
	out := make([]FeatureFlagInsight, len(rows))
	for i, r := range rows {
		out[i] = FeatureFlagInsight{
			FlagKey:       r.FlagKey,
			Variant:       r.Variant,
			Traces:        r.Traces,
			AvgDurationMs: sanitizeFloat(r.AvgDurationMs),
			AvgTokens:     sanitizeFloat(r.AvgTokens),
			ErrorRate:     metrics.Percentage(r.ErrorTraces, r.Traces),
		}
	}
	return out
}

func mapModelDrift(rows []modelDriftRow) []ModelDriftInsight {
	out := make([]ModelDriftInsight, len(rows))
	for i, r := range rows {
		out[i] = ModelDriftInsight(r)
	}
	return out
}

func mapIdentities(rows []identityRow) []IdentityInsight {
	out := make([]IdentityInsight, len(rows))
	for i, r := range rows {
		out[i] = IdentityInsight{
			ID:            r.ID,
			Traces:        r.Traces,
			Tokens:        r.Tokens,
			Cost:          shared.FinitePtr(r.Cost),
			ErrorRate:     metrics.Percentage(r.ErrorTraces, r.Traces),
			AvgDurationMs: sanitizeFloat(r.AvgDurationMs),
		}
	}
	return out
}
