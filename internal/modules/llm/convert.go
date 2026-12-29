package llm

import (
	llmv1 "github.com/optikklabs/proto/gen/go/optikk/query/llm/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/llm/insights"
	"github.com/optikklabs/query/internal/modules/llm/overview"
	"github.com/optikklabs/query/internal/modules/llm/scores"
	"github.com/optikklabs/query/internal/modules/llm/traces"
	"github.com/optikklabs/query/internal/shared/contracts"
)

func toProtoOverviewWindow(w overview.OverviewWindow) *llmv1.OverviewWindow {
	return &llmv1.OverviewWindow{
		LlmSpans:     w.LLMSpans,
		ToolSpans:    w.ToolSpans,
		AgentSpans:   w.AgentSpans,
		TotalSpans:   w.TotalSpans,
		ErrorSpans:   w.ErrorSpans,
		Traces:       w.Traces,
		InputTokens:  w.InputTokens,
		OutputTokens: w.OutputTokens,
		ErrorRate:    w.ErrorRate,
		P50Ms:        w.P50Ms,
		P95Ms:        w.P95Ms,
		P99Ms:        w.P99Ms,
		AgentP50Ms:   w.AgentP50Ms,
		AgentP95Ms:   w.AgentP95Ms,
		AgentP99Ms:   w.AgentP99Ms,
		Cost:         w.Cost,
		KnownCost:    w.KnownCost,
		UnpricedRows: w.UnpricedRows,
	}
}

func toProtoOverview(resp overview.OverviewResponse) *llmv1.OverviewResponse {
	return &llmv1.OverviewResponse{
		Current:  toProtoOverviewWindow(resp.Current),
		Previous: toProtoOverviewWindow(resp.Previous),
		Series: &llmv1.OverviewSeries{
			TimestampsMs: resp.Series.TimestampsMs,
			LlmSpans:     resp.Series.LLMSpans,
			ToolSpans:    resp.Series.ToolSpans,
			InputTokens:  resp.Series.InputTokens,
			OutputTokens: resp.Series.OutputTokens,
			ErrorRate:    grpcutil.NullableDoubles(resp.Series.ErrorRate),
			P50Ms:        grpcutil.NullableDoubles(resp.Series.P50Ms),
			P95Ms:        grpcutil.NullableDoubles(resp.Series.P95Ms),
			P99Ms:        grpcutil.NullableDoubles(resp.Series.P99Ms),
			AgentP95Ms:   grpcutil.NullableDoubles(resp.Series.AgentP95Ms),
			Cost:         grpcutil.NullableDoubles(resp.Series.Cost),
		},
	}
}

func toProtoIdentities(rows []insights.IdentityInsight) []*llmv1.IdentityInsight {
	out := make([]*llmv1.IdentityInsight, len(rows))
	for i, r := range rows {
		out[i] = &llmv1.IdentityInsight{
			Id:            r.ID,
			Traces:        r.Traces,
			Tokens:        r.Tokens,
			Cost:          r.Cost,
			ErrorRate:     r.ErrorRate,
			AvgDurationMs: r.AvgDurationMs,
		}
	}
	return out
}

func toProtoInsights(resp insights.InsightsResponse) *llmv1.InsightsResponse {
	ops := make([]*llmv1.OperationBreakdown, len(resp.Operations))
	for i, o := range resp.Operations {
		ops[i] = &llmv1.OperationBreakdown{
			Operation: o.Operation, Vendor: o.Vendor, Calls: o.Calls, ErrorCount: o.ErrorCount, ErrorRate: o.ErrorRate,
			InputTokens: o.InputTokens, OutputTokens: o.OutputTokens, P50Ms: o.P50Ms, P95Ms: o.P95Ms, P99Ms: o.P99Ms,
		}
	}
	tools := make([]*llmv1.ToolInsight, len(resp.Tools))
	for i, t := range resp.Tools {
		tools[i] = &llmv1.ToolInsight{
			ToolName: t.ToolName, Service: t.Service, Calls: t.Calls, ErrorCount: t.ErrorCount, ErrorRate: t.ErrorRate,
			P50Ms: t.P50Ms, P95Ms: t.P95Ms, AvgResultBytes: t.AvgResultBytes,
		}
	}
	agents := make([]*llmv1.AgentInsight, len(resp.Agents))
	for i, a := range resp.Agents {
		agents[i] = &llmv1.AgentInsight{
			AgentName: a.AgentName, Runs: a.Runs, ErrorCount: a.ErrorCount,
			P50Ms: a.P50Ms, P95Ms: a.P95Ms, P99Ms: a.P99Ms, Nodes: a.Nodes, Edges: a.Edges,
		}
	}
	reasons := make([]*llmv1.FinishReasonRow, len(resp.FinishReasons))
	for i, r := range resp.FinishReasons {
		reasons[i] = &llmv1.FinishReasonRow{
			Reason: r.Reason, Count: r.Count, AvgInputTokens: r.AvgInputTokens, AvgOutputTokens: r.AvgOutputTokens,
		}
	}
	steps := make([]*llmv1.StepInsight, len(resp.Steps))
	for i, st := range resp.Steps {
		steps[i] = &llmv1.StepInsight{
			Step: st.Step, Calls: st.Calls, AvgInputTokens: st.AvgInputTokens, AvgOutputTokens: st.AvgOutputTokens,
			AvgDurationMs: st.AvgDurationMs, AvgTokensPerSec: st.AvgTokensPerSec,
		}
	}
	buckets := make([]*llmv1.CallsBucket, len(resp.CallsHistogram))
	for i, b := range resp.CallsHistogram {
		buckets[i] = &llmv1.CallsBucket{Bucket: b.Bucket, Traces: b.Traces}
	}
	prompts := make([]*llmv1.PromptInsight, len(resp.TopPrompts))
	for i, p := range resp.TopPrompts {
		prompts[i] = &llmv1.PromptInsight{
			PromptPreview: p.PromptPreview, Traces: p.Traces, AvgInputTokens: p.AvgInputTokens, AvgOutputTokens: p.AvgOutputTokens,
			TotalCost: p.TotalCost, AvgDurationMs: p.AvgDurationMs, ErrorRate: p.ErrorRate,
		}
	}
	flags := make([]*llmv1.FeatureFlagInsight, len(resp.FeatureFlags))
	for i, f := range resp.FeatureFlags {
		flags[i] = &llmv1.FeatureFlagInsight{
			FlagKey: f.FlagKey, Variant: f.Variant, Traces: f.Traces,
			AvgDurationMs: f.AvgDurationMs, AvgTokens: f.AvgTokens, ErrorRate: f.ErrorRate,
		}
	}
	drift := make([]*llmv1.ModelDriftInsight, len(resp.ModelDrift))
	for i, d := range resp.ModelDrift {
		drift[i] = &llmv1.ModelDriftInsight{RequestModel: d.RequestModel, ResponseModel: d.ResponseModel, Calls: d.Calls}
	}
	return &llmv1.InsightsResponse{
		Operations: ops, Tools: tools, Agents: agents, FinishReasons: reasons, Steps: steps,
		LoopSummary: &llmv1.LoopSummary{
			TotalTraces: resp.LoopSummary.TotalTraces, AvgLlmCallsPerTrace: resp.LoopSummary.AvgLlmCallsPerTrace,
			P95LlmCallsPerTrace: resp.LoopSummary.P95LlmCallsPerTrace, MaxLlmCallsPerTrace: resp.LoopSummary.MaxLlmCallsPerTrace,
			AvgToolCallsPerTrace: resp.LoopSummary.AvgToolCallsPerTrace, UniquePrompts: resp.LoopSummary.UniquePrompts,
		},
		CallsHistogram: buckets, TopPrompts: prompts,
		LatencySplit: &llmv1.LatencySplit{
			Traces: resp.LatencySplit.Traces, AvgTraceMs: resp.LatencySplit.AvgTraceMs,
			AvgLlmMs: resp.LatencySplit.AvgLlmMs, AvgToolMs: resp.LatencySplit.AvgToolMs, AvgOtherMs: resp.LatencySplit.AvgOtherMs,
		},
		FeatureFlags: flags, ModelDrift: drift,
		TopUsers: toProtoIdentities(resp.TopUsers), TopSessions: toProtoIdentities(resp.TopSessions),
	}
}

func toProtoModels(resp contracts.ItemsResponse[overview.ModelUsage]) *llmv1.ModelsResponse {
	items := make([]*llmv1.ModelUsage, len(resp.Items))
	for i, m := range resp.Items {
		items[i] = &llmv1.ModelUsage{
			Model: m.Model, Vendor: m.Vendor, Provider: m.Provider, Traces: m.Traces, LlmCalls: m.LLMCalls,
			ErrorCount: m.ErrorCount, ErrorRate: m.ErrorRate, InputTokens: m.InputTokens, OutputTokens: m.OutputTokens,
			OutputTokensPerSec: m.OutputTokensPerSec, P50Ms: m.P50Ms, P95Ms: m.P95Ms, P99Ms: m.P99Ms, Cost: m.Cost,
		}
	}
	return &llmv1.ModelsResponse{Items: items}
}

func toProtoScoresSummary(resp contracts.ItemsResponse[scores.ScoreSummary]) *llmv1.ScoresSummaryResponse {
	items := make([]*llmv1.ScoreSummary, len(resp.Items))
	for i, sc := range resp.Items {
		items[i] = &llmv1.ScoreSummary{
			Name: sc.Name, DataType: sc.DataType, Count: sc.Count,
			Mean: sc.Mean, TrueRate: sc.TrueRate, Categories: sc.Categories,
		}
	}
	return &llmv1.ScoresSummaryResponse{Items: items}
}

func toProtoTraceScores(items []traces.TraceScore) []*llmv1.TraceScore {
	out := make([]*llmv1.TraceScore, len(items))
	for i, sc := range items {
		out[i] = &llmv1.TraceScore{
			SpanId: sc.SpanID, Name: sc.Name, DataType: sc.DataType, Value: sc.Value,
			StringValue: sc.StringValue, Source: sc.Source, Comment: sc.Comment,
		}
	}
	return out
}

func toProtoLLMTraces(resp traces.TracesQueryResponse) *llmv1.QueryLLMTracesResponse {
	results := make([]*llmv1.LLMTrace, len(resp.Results))
	for i, tr := range resp.Results {
		results[i] = &llmv1.LLMTrace{
			TraceId: tr.TraceID, StartMs: tr.StartMs, DurationMs: tr.DurationMs, Service: tr.Service,
			Operation: tr.Operation, Status: tr.Status, HasError: tr.HasError, Level: tr.Level,
			Vendor: tr.Vendor, Model: tr.Model, UserId: tr.UserID, SessionId: tr.SessionID, Tags: tr.Tags,
			LlmCalls: tr.LLMCalls, ToolCalls: tr.ToolCalls, PromptPreview: tr.PromptPreview,
			InputTokens: tr.InputTokens, OutputTokens: tr.OutputTokens, Cost: tr.Cost,
			Scores: toProtoTraceScores(tr.Scores),
		}
	}
	return &llmv1.QueryLLMTracesResponse{Results: results, PageInfo: grpcutil.PageInfoToProto(resp.PageInfo)}
}

func toProtoTraceDetail(resp traces.TraceDetailResponse) *llmv1.TraceDetailResponse {
	spans := make([]*llmv1.LLMSpan, len(resp.Spans))
	for i, sp := range resp.Spans {
		events := make([]*llmv1.LLMSpanEvent, len(sp.Events))
		for j, ev := range sp.Events {
			events[j] = &llmv1.LLMSpanEvent{Name: ev.Name, TimestampMs: ev.TimestampMs, Attributes: ev.Attributes}
		}
		spans[i] = &llmv1.LLMSpan{
			SpanId: sp.SpanID, ParentSpanId: sp.ParentSpanID, Name: sp.Name, Service: sp.Service,
			Operation: sp.Operation, SpanKind: sp.SpanKind, Vendor: sp.Vendor, Model: sp.Model,
			ResponseModel: sp.ResponseModel, StartMs: sp.StartMs, DurationMs: sp.DurationMs, HasError: sp.HasError,
			StatusMessage: sp.StatusMessage, ExceptionType: sp.ExceptionType, ExceptionMessage: sp.ExceptionMsg,
			ExceptionStacktrace: sp.ExceptionStack, InputTokens: sp.InputTokens, OutputTokens: sp.OutputTokens,
			Cost: sp.Cost, Tags: sp.Tags, PromptName: sp.PromptName, PromptVersion: sp.PromptVersion,
			Prompt: sp.Prompt, Completion: sp.Completion, PromptTruncated: sp.PromptTruncated,
			CompletionTruncated: sp.CompletionTruncated, Attributes: sp.Attributes, Events: events,
		}
	}
	return &llmv1.TraceDetailResponse{
		TraceId: resp.TraceID, Name: resp.Name, Service: resp.Service, Environment: resp.Environment,
		UserId: resp.UserID, SessionId: resp.SessionID, Release: resp.Release, StartMs: resp.StartMs,
		DurationMs: resp.DurationMs, HasError: resp.HasError, Prompt: resp.Prompt, Output: resp.Output,
		InputTokens: resp.InputTokens, OutputTokens: resp.OutputTokens, Cost: resp.Cost,
		Spans: spans, Scores: toProtoTraceScores(resp.Scores),
	}
}
