package overview

import (
	"context"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/modules/llm/shared"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func inferProvider(vendor, model string) string {
	m := strings.ToLower(model)
	switch {
	case strings.HasPrefix(m, "claude"):
		return "anthropic"
	case strings.HasPrefix(m, "gpt"), strings.HasPrefix(m, "o1"), strings.HasPrefix(m, "o3"), strings.HasPrefix(m, "o4"), strings.HasPrefix(m, "text-embedding"):
		return "openai"
	case strings.HasPrefix(m, "gemini"):
		return "gcp.vertex_ai"
	default:
		return vendor
	}
}

func (s *Service) Models(ctx context.Context, tenantID, startMs, endMs int64) (contracts.ItemsResponse[ModelUsage], error) {
	var (
		rows       []modelUsageRow
		traceStats []modelTraceStatsRow
	)
	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		rows, err = s.repo.ModelUsage(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("model usage", err)
	})
	g.Go(func() error {
		var err error
		traceStats, err = s.repo.ModelTraceStats(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("model trace stats", err)
	})
	if err := g.Wait(); err != nil {
		return contracts.ItemsResponse[ModelUsage]{}, err
	}
	statsByModel := make(map[string]modelTraceStatsRow, len(traceStats))
	for _, ts := range traceStats {
		statsByModel[ts.Model] = ts
	}
	models := make([]ModelUsage, len(rows))
	for i, r := range rows {
		hasData := r.LLMCalls > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, hasData, "llm.models.p50Ms")
		if err != nil {
			return contracts.ItemsResponse[ModelUsage]{}, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, hasData, "llm.models.p95Ms")
		if err != nil {
			return contracts.ItemsResponse[ModelUsage]{}, err
		}
		p99, err := spanstats.FiniteQuantile(r.QS, 2, hasData, "llm.models.p99Ms")
		if err != nil {
			return contracts.ItemsResponse[ModelUsage]{}, err
		}
		ts := statsByModel[r.Model]
		models[i] = ModelUsage{
			Model:              r.Model,
			Vendor:             r.Vendor,
			Provider:           inferProvider(r.Vendor, r.Model),
			Traces:             ts.Traces,
			LLMCalls:           r.LLMCalls,
			ErrorCount:         r.ErrorCount,
			ErrorRate:          metrics.Percentage(r.ErrorCount, r.LLMCalls),
			InputTokens:        r.InputTokens,
			OutputTokens:       r.OutputTokens,
			OutputTokensPerSec: shared.FinitePtr(ts.TokensPerSec),
			P50Ms:              p50,
			P95Ms:              p95,
			P99Ms:              p99,
			Cost:               r.Cost,
		}
	}
	return contracts.ItemsResponse[ModelUsage]{Items: models}, nil
}

func (s *Service) Overview(ctx context.Context, tenantID, startMs, endMs int64) (OverviewResponse, error) {
	var (
		windows []overviewWindowRow
		counts  []traceCountRow
		series  []overviewSeriesRow
	)
	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		windows, err = s.repo.OverviewWindows(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("overview windows", err)
	})
	g.Go(func() error {
		var err error
		counts, err = s.repo.TraceCounts(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("trace counts", err)
	})
	g.Go(func() error {
		var err error
		series, err = s.repo.OverviewSeries(groupCtx, tenantID, startMs, endMs)
		return shared.WrapLLMError("overview series", err)
	})
	if err := g.Wait(); err != nil {
		return OverviewResponse{}, err
	}

	var resp OverviewResponse
	for _, w := range windows {
		hasLLM := w.LLMSpans > 0
		hasAgent := w.AgentSpans > 0
		p50, err := spanstats.FiniteQuantile(w.QS, 0, hasLLM, "llm.overview.p50Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		p95, err := spanstats.FiniteQuantile(w.QS, 1, hasLLM, "llm.overview.p95Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		p99, err := spanstats.FiniteQuantile(w.QS, 2, hasLLM, "llm.overview.p99Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		agentP50, err := spanstats.FiniteQuantile(w.AgentQS, 0, hasAgent, "llm.overview.agentP50Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		agentP95, err := spanstats.FiniteQuantile(w.AgentQS, 1, hasAgent, "llm.overview.agentP95Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		agentP99, err := spanstats.FiniteQuantile(w.AgentQS, 2, hasAgent, "llm.overview.agentP99Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		win := OverviewWindow{
			LLMSpans:     w.LLMSpans,
			ToolSpans:    w.ToolSpans,
			AgentSpans:   w.AgentSpans,
			TotalSpans:   w.TotalSpans,
			ErrorSpans:   w.ErrorSpans,
			InputTokens:  w.InputTokens,
			OutputTokens: w.OutputTokens,
			ErrorRate:    metrics.Percentage(w.ErrorSpans, w.TotalSpans),
			P50Ms:        p50,
			P95Ms:        p95,
			P99Ms:        p99,
			AgentP50Ms:   agentP50,
			AgentP95Ms:   agentP95,
			AgentP99Ms:   agentP99,
			Cost:         w.Cost,
			KnownCost:    w.KnownCost,
			UnpricedRows: w.UnpricedRows,
		}
		if w.IsCurrent == 1 {
			resp.Current = win
		} else {
			resp.Previous = win
		}
	}
	for _, c := range counts {
		if c.IsCurrent == 1 {
			resp.Current.Traces = c.Traces
		} else {
			resp.Previous.Traces = c.Traces
		}
	}
	outSeries, err := transposeOverviewSeries(series)
	if err != nil {
		return OverviewResponse{}, err
	}
	resp.Series = outSeries
	return resp, nil
}

func transposeOverviewSeries(rows []overviewSeriesRow) (OverviewSeries, error) {
	out := OverviewSeries{
		TimestampsMs: make([]int64, len(rows)),
		LLMSpans:     make([]uint64, len(rows)),
		ToolSpans:    make([]uint64, len(rows)),
		InputTokens:  make([]uint64, len(rows)),
		OutputTokens: make([]uint64, len(rows)),
		ErrorRate:    make([]*float64, len(rows)),
		P50Ms:        make([]*float64, len(rows)),
		P95Ms:        make([]*float64, len(rows)),
		P99Ms:        make([]*float64, len(rows)),
		AgentP95Ms:   make([]*float64, len(rows)),
		Cost:         make([]*float64, len(rows)),
	}
	for i, r := range rows {
		hasLLM := r.LLMSpans > 0
		hasAgent := r.AgentSpans > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, hasLLM, "llm.overview.series.p50Ms")
		if err != nil {
			return OverviewSeries{}, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, hasLLM, "llm.overview.series.p95Ms")
		if err != nil {
			return OverviewSeries{}, err
		}
		p99, err := spanstats.FiniteQuantile(r.QS, 2, hasLLM, "llm.overview.series.p99Ms")
		if err != nil {
			return OverviewSeries{}, err
		}
		agentP95, err := spanstats.FiniteQuantile(r.AgentQS, 1, hasAgent, "llm.overview.series.agentP95Ms")
		if err != nil {
			return OverviewSeries{}, err
		}
		out.TimestampsMs[i] = r.BucketAt.UnixMilli()
		out.LLMSpans[i] = r.LLMSpans
		out.ToolSpans[i] = r.ToolSpans
		out.InputTokens[i] = r.InputTokens
		out.OutputTokens[i] = r.OutputTokens
		out.ErrorRate[i] = metrics.Percentage(r.ErrorSpans, r.TotalSpans)
		out.P50Ms[i] = p50
		out.P95Ms[i] = p95
		out.P99Ms[i] = p99
		out.AgentP95Ms[i] = agentP95
		out.Cost[i] = r.Cost
	}
	return out, nil
}
