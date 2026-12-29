package llm

import (
	"context"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	llmv1 "github.com/optikklabs/proto/gen/go/optikk/query/llm/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/modules/llm/insights"
	"github.com/optikklabs/query/internal/modules/llm/overview"
	"github.com/optikklabs/query/internal/modules/llm/scores"
	"github.com/optikklabs/query/internal/modules/llm/traces"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

func RegisterGRPC(srv grpc.ServiceRegistrar, ovSvc *overview.Service, insSvc *insights.Service, trSvc *traces.Service, scoreSvc *scores.Service) {
	llmv1.RegisterLLMServiceServer(srv, &grpcHandler{
		overview: ovSvc,
		insights: insSvc,
		traces:   trSvc,
		scores:   scoreSvc,
	})
}

type grpcHandler struct {
	llmv1.UnimplementedLLMServiceServer
	overview *overview.Service
	insights *insights.Service
	traces   *traces.Service
	scores   *scores.Service
}

func (g *grpcHandler) GetLLMOverview(ctx context.Context, req *commonv1.TimeRange) (*llmv1.OverviewResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.overview.Overview(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query LLM overview")
	}
	return toProtoOverview(resp), nil
}

func (g *grpcHandler) GetLLMInsights(ctx context.Context, req *commonv1.TimeRange) (*llmv1.InsightsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.insights.Insights(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query LLM insights")
	}
	return toProtoInsights(resp), nil
}

func (g *grpcHandler) GetLLMModels(ctx context.Context, req *commonv1.TimeRange) (*llmv1.ModelsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.overview.Models(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query LLM models")
	}
	return toProtoModels(resp), nil
}

func (g *grpcHandler) GetLLMScoresSummary(ctx context.Context, req *commonv1.TimeRange) (*llmv1.ScoresSummaryResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.scores.Summary(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query score summary")
	}
	return toProtoScoresSummary(resp), nil
}

func (g *grpcHandler) QueryLLMTraces(ctx context.Context, req *llmv1.QueryLLMTracesRequest) (*llmv1.QueryLLMTracesResponse, error) {
	preds := make([]traces.TracePredicate, len(req.Predicates))
	for i, p := range req.Predicates {
		preds[i] = traces.TracePredicate{Field: p.Field, Op: p.Op, Values: p.Values}
	}
	resp, err := g.traces.QueryTraces(ctx, contracts.TenantFrom(ctx).TenantID, traces.TracesQueryRequest{
		Predicates: preds, StartMs: req.StartMs, EndMs: req.EndMs, Limit: int(req.Limit), Cursor: req.Cursor,
		Services: req.Services, Vendors: req.Vendors, Models: req.Models, Status: req.Status,
		MinDurationMs: req.MinDurationMs, MaxDurationMs: req.MaxDurationMs,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query LLM traces")
	}
	return toProtoLLMTraces(resp), nil
}

func (g *grpcHandler) GetLLMTrace(ctx context.Context, req *llmv1.LLMTraceRequest) (*llmv1.TraceDetailResponse, error) {
	if req.TraceId == "" {
		return nil, grpcerr.InvalidArgument(ctx, "traceId is required")
	}
	if err := filterutil.ValidateBoundedTimeRange(req.StartMs, req.EndMs, 0); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.traces.TraceDetail(ctx, contracts.TenantFrom(ctx).TenantID, req.TraceId, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load LLM trace")
	}
	return toProtoTraceDetail(resp), nil
}

func (g *grpcHandler) GetLLMSpanIO(ctx context.Context, req *llmv1.LLMSpanIORequest) (*llmv1.SpanIOResponse, error) {
	if req.TraceId == "" || req.SpanId == "" {
		return nil, grpcerr.InvalidArgument(ctx, "traceId and spanId are required")
	}
	if err := filterutil.ValidateBoundedTimeRange(req.StartMs, req.EndMs, 0); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.traces.SpanIO(ctx, contracts.TenantFrom(ctx).TenantID, req.TraceId, req.SpanId, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load LLM span content")
	}
	return &llmv1.SpanIOResponse{
		TraceId: resp.TraceID, SpanId: resp.SpanID, Prompt: resp.Prompt, Completion: resp.Completion,
	}, nil
}
