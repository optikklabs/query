package ingestion

import (
	"context"
	"time"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	ingestionv1 "github.com/optikklabs/proto/gen/go/optikk/query/ingestion/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/modules/ingestion/core"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	ingestionv1.UnimplementedIngestionServiceServer
	svc *core.Service
}

func newGRPCHandler(svc *core.Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) VerifyIngestion(ctx context.Context, req *commonv1.TimeRange) (*ingestionv1.SignalCounts, error) {
	if err := filterutil.ValidateBoundedTimeRange(req.StartMs, req.EndMs, (48 * time.Hour).Milliseconds()); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	counts, err := g.svc.Verify(ctx, types.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to verify telemetry")
	}
	return &ingestionv1.SignalCounts{
		Logs:             counts.Logs,
		Spans:            counts.Spans,
		MetricDatapoints: counts.Metrics,
	}, nil
}

func (g *grpcHandler) GetIngestionOverview(ctx context.Context, req *commonv1.TimeRange) (*ingestionv1.OverviewResponse, error) {
	if err := filterutil.ValidateBoundedTimeRange(req.StartMs, req.EndMs, (31 * 24 * time.Hour).Milliseconds()); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svc.Overview(ctx, types.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query ingestion overview")
	}
	return toProtoOverview(resp), nil
}
