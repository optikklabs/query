package metrics

import (
	"context"

	metricsv1 "github.com/optikklabs/proto/gen/go/optikk/query/metrics/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/modules/metrics/core"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	metricsv1.UnimplementedMetricsServiceServer
	svc *core.Service
}

func newGRPCHandler(svc *core.Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) ListMetricNames(ctx context.Context, req *metricsv1.ListMetricNamesRequest) (*metricsv1.MetricNamesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	entries, err := g.svc.ListMetricNames(ctx, types.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Search, int(req.Limit))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list metric names")
	}
	return toProtoMetricNames(entries), nil
}

func (g *grpcHandler) ListMetricTags(ctx context.Context, req *metricsv1.ListMetricTagsRequest) (*metricsv1.MetricTagsResponse, error) {
	if req.MetricName == "" {
		return nil, grpcerr.InvalidArgument(ctx, "metricName is required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	tags, err := g.svc.ListTags(ctx, types.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.MetricName, req.TagKey)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list tags")
	}
	return toProtoMetricTags(tags), nil
}

func (g *grpcHandler) QueryMetrics(ctx context.Context, req *metricsv1.QueryMetricsRequest) (*metricsv1.QueryMetricsResponse, error) {
	qReq := fromProtoQueryRequest(req)
	if err := core.ValidateQueryRequest(qReq); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid explorer query")
	}
	res, err := g.svc.Query(ctx, types.TenantFrom(ctx).TenantID, qReq)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to execute explorer query")
	}
	return toProtoQueryResponse(res), nil
}
