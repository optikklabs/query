package overview

import (
	"time"
)

type ModelUsage struct {
	Model              string   `json:"model"`
	Vendor             string   `json:"vendor"`
	Provider           string   `json:"provider"`
	Traces             uint64   `json:"traces"`
	LLMCalls           uint64   `json:"llmCalls"`
	ErrorCount         uint64   `json:"errorCount"`
	ErrorRate          *float64 `json:"errorRate"`
	InputTokens        uint64   `json:"inputTokens"`
	OutputTokens       uint64   `json:"outputTokens"`
	OutputTokensPerSec *float64 `json:"outputTokensPerSec"`
	P50Ms              *float64 `json:"p50Ms"`
	P95Ms              *float64 `json:"p95Ms"`
	P99Ms              *float64 `json:"p99Ms"`
	Cost               *float64 `json:"cost"`
}

type modelUsageRow struct {
	Model        string    `ch:"model"`
	Vendor       string    `ch:"vendor"`
	LLMCalls     uint64    `ch:"llm_calls"`
	ErrorCount   uint64    `ch:"error_count"`
	InputTokens  uint64    `ch:"in_tokens"`
	OutputTokens uint64    `ch:"out_tokens"`
	QS           []float64 `ch:"qs"`
	Cost         *float64  `ch:"cost"`
}

type modelTraceStatsRow struct {
	Model        string   `ch:"model"`
	Traces       uint64   `ch:"traces"`
	TokensPerSec *float64 `ch:"tok_per_sec"`
}

type OverviewResponse struct {
	Current  OverviewWindow `json:"current"`
	Previous OverviewWindow `json:"previous"`
	Series   OverviewSeries `json:"series"`
}

type OverviewWindow struct {
	LLMSpans     uint64   `json:"llmSpans"`
	ToolSpans    uint64   `json:"toolSpans"`
	AgentSpans   uint64   `json:"agentSpans"`
	TotalSpans   uint64   `json:"totalSpans"`
	ErrorSpans   uint64   `json:"errorSpans"`
	Traces       uint64   `json:"traces"`
	InputTokens  uint64   `json:"inputTokens"`
	OutputTokens uint64   `json:"outputTokens"`
	ErrorRate    *float64 `json:"errorRate"`
	P50Ms        *float64 `json:"p50Ms"`
	P95Ms        *float64 `json:"p95Ms"`
	P99Ms        *float64 `json:"p99Ms"`
	AgentP50Ms   *float64 `json:"agentP50Ms"`
	AgentP95Ms   *float64 `json:"agentP95Ms"`
	AgentP99Ms   *float64 `json:"agentP99Ms"`
	Cost         *float64 `json:"cost"`
	KnownCost    float64  `json:"knownCost"`
	UnpricedRows uint64   `json:"unpricedRows"`
}

type OverviewSeries struct {
	TimestampsMs []int64    `json:"timestampsMs"`
	LLMSpans     []uint64   `json:"llmSpans"`
	ToolSpans    []uint64   `json:"toolSpans"`
	InputTokens  []uint64   `json:"inputTokens"`
	OutputTokens []uint64   `json:"outputTokens"`
	ErrorRate    []*float64 `json:"errorRate"`
	P50Ms        []*float64 `json:"p50Ms"`
	P95Ms        []*float64 `json:"p95Ms"`
	P99Ms        []*float64 `json:"p99Ms"`
	AgentP95Ms   []*float64 `json:"agentP95Ms"`
	Cost         []*float64 `json:"cost"`
}

type overviewWindowRow struct {
	IsCurrent    uint8     `ch:"is_current"`
	LLMSpans     uint64    `ch:"llm_spans"`
	ToolSpans    uint64    `ch:"tool_spans"`
	AgentSpans   uint64    `ch:"agent_spans"`
	TotalSpans   uint64    `ch:"total_spans"`
	ErrorSpans   uint64    `ch:"error_spans"`
	InputTokens  uint64    `ch:"in_tokens"`
	OutputTokens uint64    `ch:"out_tokens"`
	QS           []float64 `ch:"qs"`
	AgentQS      []float64 `ch:"agent_qs"`
	Cost         *float64  `ch:"cost"`
	KnownCost    float64   `ch:"known_cost"`
	UnpricedRows uint64    `ch:"unpriced_rows"`
}

type overviewSeriesRow struct {
	BucketAt     time.Time `ch:"bucket_at"`
	LLMSpans     uint64    `ch:"llm_spans"`
	ToolSpans    uint64    `ch:"tool_spans"`
	AgentSpans   uint64    `ch:"agent_spans"`
	TotalSpans   uint64    `ch:"total_spans"`
	ErrorSpans   uint64    `ch:"error_spans"`
	InputTokens  uint64    `ch:"in_tokens"`
	OutputTokens uint64    `ch:"out_tokens"`
	QS           []float64 `ch:"qs"`
	AgentQS      []float64 `ch:"agent_qs"`
	Cost         *float64  `ch:"cost"`
}

type traceCountRow struct {
	IsCurrent uint8  `ch:"is_current"`
	Traces    uint64 `ch:"traces"`
}
