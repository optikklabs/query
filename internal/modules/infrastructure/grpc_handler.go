package infrastructure

import (
	"context"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	infrav1 "github.com/optikklabs/proto/gen/go/optikk/query/infra/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	infrav1.UnimplementedInfrastructureServiceServer
	svcs services
}

func newGRPCHandler(svcs services) *grpcHandler { return &grpcHandler{svcs: svcs} }

func (g *grpcHandler) ListHosts(ctx context.Context, req *infrav1.ListHostsRequest) (*infrav1.ListHostsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.hosts.GetHosts(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Service)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query hosts")
	}
	return toProtoHosts(rows), nil
}

func (g *grpcHandler) GetHostOverview(ctx context.Context, req *infrav1.HostRequest) (*infrav1.HostOverview, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.hostDetail.GetHostOverview(ctx, contracts.TenantFrom(ctx).TenantID, req.Host, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query host overview")
	}
	return toProtoHostOverview(resp), nil
}

func (g *grpcHandler) GetHostSeries(ctx context.Context, req *infrav1.HostSeriesRequest) (*infrav1.SeriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.hostDetail.GetHostSeries(ctx, contracts.TenantFrom(ctx).TenantID, req.Host, req.Metric, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query host series")
	}
	return toProtoSeries(rows), nil
}

func (g *grpcHandler) ListFleetPods(ctx context.Context, req *infrav1.ListFleetPodsRequest) (*infrav1.ListFleetPodsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.fleet.GetFleetPods(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Host)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query fleet pods")
	}
	return toProtoFleetPods(rows), nil
}

func (g *grpcHandler) GetPodOverview(ctx context.Context, req *infrav1.PodRequest) (*infrav1.PodOverview, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.containers.GetPodOverview(ctx, contracts.TenantFrom(ctx).TenantID, req.Pod, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query pod overview")
	}
	return toProtoPodOverview(resp), nil
}

func (g *grpcHandler) GetPodSeries(ctx context.Context, req *infrav1.PodSeriesRequest) (*infrav1.SeriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.containers.GetPodSeries(ctx, contracts.TenantFrom(ctx).TenantID, req.Pod, req.Metric, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query pod series")
	}
	return toProtoSeries(rows), nil
}

func (g *grpcHandler) ListNodes(ctx context.Context, req *commonv1.TimeRange) (*infrav1.ListNodesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.nodes.GetInfrastructureNodes(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query node health")
	}
	return toProtoNodes(rows), nil
}

func (g *grpcHandler) GetNodesSummary(ctx context.Context, req *commonv1.TimeRange) (*infrav1.InfraNodeSummary, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.nodes.GetInfrastructureNodeSummary(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query node summary")
	}
	return &infrav1.InfraNodeSummary{
		HealthyNodes:   resp.HealthyNodes,
		DegradedNodes:  resp.DegradedNodes,
		UnhealthyNodes: resp.UnhealthyNodes,
		TotalPods:      resp.TotalPods,
	}, nil
}

func (g *grpcHandler) GetNodeServices(ctx context.Context, req *infrav1.HostRequest) (*infrav1.InfraNodeServicesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.nodes.GetInfrastructureNodeServices(ctx, contracts.TenantFrom(ctx).TenantID, req.Host, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query node services")
	}
	return toProtoNodeServices(rows), nil
}

func (g *grpcHandler) GetCPUAvg(ctx context.Context, req *commonv1.TimeRange) (*infrav1.MetricValue, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.containers.GetAvgCPU(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query avg CPU")
	}
	return &infrav1.MetricValue{Value: resp.Value}, nil
}

func (g *grpcHandler) GetMemoryAvg(ctx context.Context, req *commonv1.TimeRange) (*infrav1.MetricValue, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.containers.GetAvgMemory(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query avg memory")
	}
	return &infrav1.MetricValue{Value: resp.Value}, nil
}
