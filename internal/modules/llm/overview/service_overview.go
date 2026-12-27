package overview

import (
	"context"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

func (s *Service) Models(ctx context.Context, tenantID, startMs, endMs int64) (contracts.ItemsResponse[ModelUsage], error) {
	rows, err := s.repo.ModelUsage(ctx, tenantID, startMs, endMs)
	if err != nil {
		return contracts.ItemsResponse[ModelUsage]{}, err
	}
	models := make([]ModelUsage, len(rows))
	for i, r := range rows {
		hasData := r.Traces > 0
		p50, err := spanstats.FiniteQuantile(r.QS, 0, hasData, "llm.models.p50Ms")
		if err != nil {
			return contracts.ItemsResponse[ModelUsage]{}, err
		}
		p95, err := spanstats.FiniteQuantile(r.QS, 1, hasData, "llm.models.p95Ms")
		if err != nil {
			return contracts.ItemsResponse[ModelUsage]{}, err
		}
		models[i] = ModelUsage{
			Model:        r.Model,
			Vendor:       r.Vendor,
			Traces:       r.Traces,
			InputTokens:  r.InputTokens,
			OutputTokens: r.OutputTokens,
			P50Ms:        p50,
			P95Ms:        p95,
			Cost:         r.Cost,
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
		return wrapLLMError("overview windows", err)
	})
	g.Go(func() error {
		var err error
		counts, err = s.repo.TraceCounts(groupCtx, tenantID, startMs, endMs)
		return wrapLLMError("trace counts", err)
	})
	g.Go(func() error {
		var err error
		series, err = s.repo.OverviewSeries(groupCtx, tenantID, startMs, endMs)
		return wrapLLMError("overview series", err)
	})
	if err := g.Wait(); err != nil {
		return OverviewResponse{}, err
	}

	var resp OverviewResponse
	for _, w := range windows {
		hasData := w.TotalSpans > 0
		p50, err := spanstats.FiniteQuantile(w.QS, 0, hasData, "llm.overview.p50Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		p95, err := spanstats.FiniteQuantile(w.QS, 1, hasData, "llm.overview.p95Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		p99, err := spanstats.FiniteQuantile(w.QS, 2, hasData, "llm.overview.p99Ms")
		if err != nil {
			return OverviewResponse{}, err
		}
		win := OverviewWindow{
			LLMSpans:     w.LLMSpans,
			ToolSpans:    w.ToolSpans,
			TotalSpans:   w.TotalSpans,
			InputTokens:  w.InputTokens,
			OutputTokens: w.OutputTokens,
			ErrorRate:    metrics.Percentage(w.ErrorSpans, w.TotalSpans),
			P50Ms:        p50,
			P95Ms:        p95,
			P99Ms:        p99,
			Cost:         w.Cost,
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
		ErrorRate:    make([]*float64, len(rows)),
		P95Ms:        make([]*float64, len(rows)),
		Cost:         make([]*float64, len(rows)),
	}
	for i, r := range rows {
		p95, err := spanstats.FiniteQuantile(r.QS, 1, r.TotalSpans > 0, "llm.overview.series.p95Ms")
		if err != nil {
			return OverviewSeries{}, err
		}
		out.TimestampsMs[i] = r.BucketAt.UnixMilli()
		out.LLMSpans[i] = r.LLMSpans
		out.ToolSpans[i] = r.ToolSpans
		out.ErrorRate[i] = metrics.Percentage(r.ErrorSpans, r.TotalSpans)
		out.P95Ms[i] = p95
		out.Cost[i] = r.Cost
	}
	return out, nil
}
