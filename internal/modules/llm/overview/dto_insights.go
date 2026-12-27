package overview

type InsightsResponse struct {
	Operations     []OperationBreakdown `json:"operations"`
	Tools          []ToolInsight        `json:"tools"`
	Agents         []AgentInsight       `json:"agents"`
	FinishReasons  []FinishReasonRow    `json:"finishReasons"`
	Steps          []StepInsight        `json:"steps"`
	LoopSummary    LoopSummary          `json:"loopSummary"`
	CallsHistogram []CallsBucket        `json:"callsHistogram"`
	TopPrompts     []PromptInsight      `json:"topPrompts"`
	LatencySplit   LatencySplit         `json:"latencySplit"`
	FeatureFlags   []FeatureFlagInsight `json:"featureFlags"`
	ModelDrift     []ModelDriftInsight  `json:"modelDrift"`
	TopUsers       []IdentityInsight    `json:"topUsers"`
	TopSessions    []IdentityInsight    `json:"topSessions"`
}

type OperationBreakdown struct {
	Operation    string   `json:"operation"`
	Vendor       string   `json:"vendor"`
	Calls        uint64   `json:"calls"`
	ErrorCount   uint64   `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	InputTokens  uint64   `json:"inputTokens"`
	OutputTokens uint64   `json:"outputTokens"`
	P50Ms        *float64 `json:"p50Ms"`
	P95Ms        *float64 `json:"p95Ms"`
	P99Ms        *float64 `json:"p99Ms"`
}

type ToolInsight struct {
	ToolName       string   `json:"toolName"`
	Service        string   `json:"service"`
	Calls          uint64   `json:"calls"`
	ErrorCount     uint64   `json:"errorCount"`
	ErrorRate      *float64 `json:"errorRate"`
	P50Ms          *float64 `json:"p50Ms"`
	P95Ms          *float64 `json:"p95Ms"`
	AvgResultBytes uint64   `json:"avgResultBytes"`
}

type AgentInsight struct {
	AgentName  string   `json:"agentName"`
	Runs       uint64   `json:"runs"`
	ErrorCount uint64   `json:"errorCount"`
	P50Ms      *float64 `json:"p50Ms"`
	P95Ms      *float64 `json:"p95Ms"`
	P99Ms      *float64 `json:"p99Ms"`
	Nodes      []string `json:"nodes"`
	Edges      []string `json:"edges"`
}

type FinishReasonRow struct {
	Reason          string  `json:"reason"`
	Count           uint64  `json:"count"`
	AvgInputTokens  float64 `json:"avgInputTokens"`
	AvgOutputTokens float64 `json:"avgOutputTokens"`
}

type StepInsight struct {
	Step            uint32   `json:"step"`
	Calls           uint64   `json:"calls"`
	AvgInputTokens  float64  `json:"avgInputTokens"`
	AvgOutputTokens float64  `json:"avgOutputTokens"`
	AvgDurationMs   float64  `json:"avgDurationMs"`
	AvgTokensPerSec *float64 `json:"avgTokensPerSec"`
}

type LoopSummary struct {
	TotalTraces          uint64   `json:"totalTraces"`
	AvgLlmCallsPerTrace  float64  `json:"avgLlmCallsPerTrace"`
	P95LlmCallsPerTrace  *float64 `json:"p95LlmCallsPerTrace"`
	MaxLlmCallsPerTrace  uint64   `json:"maxLlmCallsPerTrace"`
	AvgToolCallsPerTrace float64  `json:"avgToolCallsPerTrace"`
	UniquePrompts        uint64   `json:"uniquePrompts"`
}

type CallsBucket struct {
	Bucket string `json:"bucket"`
	Traces uint64 `json:"traces"`
}

type PromptInsight struct {
	PromptPreview   string   `json:"promptPreview"`
	Traces          uint64   `json:"traces"`
	AvgInputTokens  float64  `json:"avgInputTokens"`
	AvgOutputTokens float64  `json:"avgOutputTokens"`
	TotalCost       *float64 `json:"totalCost"`
	AvgDurationMs   float64  `json:"avgDurationMs"`
	ErrorRate       *float64 `json:"errorRate"`
}

type LatencySplit struct {
	Traces     uint64  `json:"traces"`
	AvgTraceMs float64 `json:"avgTraceMs"`
	AvgLlmMs   float64 `json:"avgLlmMs"`
	AvgToolMs  float64 `json:"avgToolMs"`
	AvgOtherMs float64 `json:"avgOtherMs"`
}

type FeatureFlagInsight struct {
	FlagKey       string   `json:"flagKey"`
	Variant       string   `json:"variant"`
	Traces        uint64   `json:"traces"`
	AvgDurationMs float64  `json:"avgDurationMs"`
	AvgTokens     float64  `json:"avgTokens"`
	ErrorRate     *float64 `json:"errorRate"`
}

type ModelDriftInsight struct {
	RequestModel  string `json:"requestModel"`
	ResponseModel string `json:"responseModel"`
	Calls         uint64 `json:"calls"`
}

type IdentityInsight struct {
	ID            string   `json:"id"`
	Traces        uint64   `json:"traces"`
	Tokens        uint64   `json:"tokens"`
	Cost          *float64 `json:"cost"`
	ErrorRate     *float64 `json:"errorRate"`
	AvgDurationMs float64  `json:"avgDurationMs"`
}

// ClickHouse scan rows.
type operationRow struct {
	Operation    string    `ch:"operation"`
	Vendor       string    `ch:"vendor"`
	Calls        uint64    `ch:"calls"`
	ErrorCount   uint64    `ch:"error_count"`
	InputTokens  uint64    `ch:"in_tokens"`
	OutputTokens uint64    `ch:"out_tokens"`
	QS           []float64 `ch:"qs"`
}

type toolInsightRow struct {
	ToolName       string    `ch:"tool_name"`
	Service        string    `ch:"service"`
	Calls          uint64    `ch:"calls"`
	ErrorCount     uint64    `ch:"error_count"`
	QS             []float64 `ch:"qs"`
	AvgResultBytes uint64    `ch:"avg_result_bytes"`
}

type agentInsightRow struct {
	AgentName  string    `ch:"agent_name"`
	Runs       uint64    `ch:"runs"`
	ErrorCount uint64    `ch:"error_count"`
	QS         []float64 `ch:"qs"`
	NodesRaw   string    `ch:"nodes_raw"`
	EdgesRaw   string    `ch:"edges_raw"`
}

type finishReasonScanRow struct {
	RawReason       string  `ch:"raw_reason"`
	Count           uint64  `ch:"cnt"`
	AvgInputTokens  float64 `ch:"avg_in"`
	AvgOutputTokens float64 `ch:"avg_out"`
}

type stepInsightRow struct {
	Step            uint32   `ch:"step"`
	Calls           uint64   `ch:"calls"`
	AvgInputTokens  float64  `ch:"avg_in"`
	AvgOutputTokens float64  `ch:"avg_out"`
	AvgDurationMs   float64  `ch:"avg_ms"`
	AvgTokensPerSec *float64 `ch:"avg_tok_per_sec"`
}

type loopSummaryRow struct {
	TotalTraces          uint64   `ch:"total_traces"`
	AvgLlmCallsPerTrace  float64  `ch:"avg_llm_calls"`
	P95LlmCallsPerTrace  *float64 `ch:"p95_llm_calls"`
	MaxLlmCallsPerTrace  uint64   `ch:"max_llm_calls"`
	AvgToolCallsPerTrace float64  `ch:"avg_tool_calls"`
	UniquePrompts        uint64   `ch:"unique_prompts"`
}

type callsBucketRow struct {
	Bucket string `ch:"bucket"`
	Ord    uint8  `ch:"ord"`
	Traces uint64 `ch:"traces"`
}

type promptInsightRow struct {
	PromptPreview   string   `ch:"prompt_preview"`
	Traces          uint64   `ch:"traces"`
	AvgInputTokens  float64  `ch:"avg_in"`
	AvgOutputTokens float64  `ch:"avg_out"`
	TotalCost       *float64 `ch:"total_cost"`
	AvgDurationMs   float64  `ch:"avg_ms"`
	ErrorTraces     uint64   `ch:"error_traces"`
}

type latencySplitRow struct {
	Traces     uint64  `ch:"traces"`
	AvgTraceMs float64 `ch:"avg_trace_ms"`
	AvgLlmMs   float64 `ch:"avg_llm_ms"`
	AvgToolMs  float64 `ch:"avg_tool_ms"`
}

type featureFlagRow struct {
	FlagKey       string  `ch:"flag_key"`
	Variant       string  `ch:"variant"`
	Traces        uint64  `ch:"traces"`
	AvgDurationMs float64 `ch:"avg_ms"`
	AvgTokens     float64 `ch:"avg_tokens"`
	ErrorTraces   uint64  `ch:"error_traces"`
}

type modelDriftRow struct {
	RequestModel  string `ch:"req_model"`
	ResponseModel string `ch:"resp_model"`
	Calls         uint64 `ch:"calls"`
}

type identityRow struct {
	ID            string   `ch:"id"`
	Traces        uint64   `ch:"traces"`
	Tokens        uint64   `ch:"tokens"`
	Cost          *float64 `ch:"cost"`
	ErrorTraces   uint64   `ch:"error_traces"`
	AvgDurationMs float64  `ch:"avg_ms"`
}
