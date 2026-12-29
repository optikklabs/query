package services

import (
	"context"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	servicesv1 "github.com/optikklabs/proto/gen/go/optikk/query/services/v1"
	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/services/redfleet"
	redendpoints "github.com/optikklabs/query/internal/modules/services/redfleet/endpoints"
	redshared "github.com/optikklabs/query/internal/modules/services/redfleet/shared"
	"github.com/optikklabs/query/internal/modules/services/topology"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

func RegisterGRPC(srv grpc.ServiceRegistrar, redSvcs redfleet.Services, topoSvc *topology.Service) {
	servicesv1.RegisterServicesServiceServer(srv, &grpcHandler{
		red:  redSvcs,
		topo: topoSvc,
	})
}

type grpcHandler struct {
	servicesv1.UnimplementedServicesServiceServer
	red  redfleet.Services
	topo *topology.Service
}

func (g *grpcHandler) GetTopology(ctx context.Context, req *servicesv1.TopologyRequest) (*commonv1.TopologyResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.topo.GetTopology(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Service)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to build service topology")
	}
	return grpcutil.TopologyToProto(resp), nil
}

func (g *grpcHandler) GetFleetOverview(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.FleetOverviewResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.red.Fleet.GetFleetOverview(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query fleet overview")
	}
	return toProtoFleetOverview(resp), nil
}

func (g *grpcHandler) GetServiceSummary(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.ServiceSummaryResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.red.Summary.GetServiceSummary(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query service summary")
	}
	return &servicesv1.ServiceSummaryResponse{
		Service:           resp.ServiceName,
		RequestCount:      resp.RequestCount,
		ErrorCount:        resp.ErrorCount,
		Rps:               resp.RPS,
		ErrorRate:         resp.ErrorRate,
		P50Ms:             resp.P50Ms,
		P95Ms:             resp.P95Ms,
		P99Ms:             resp.P99Ms,
		CpuUtilization:    resp.CPUUtilization,
		MemoryUtilization: resp.MemoryUtilization,
		DiskUtilization:   resp.DiskUtilization,
	}, nil
}

func (g *grpcHandler) GetTopEndpoints(ctx context.Context, req *servicesv1.ServicePageRequest) (*servicesv1.PaginatedEndpointsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), 50, 200)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	cur, err := cursor.Decode[redendpoints.TopEndpointsCursor](req.Cursor)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid cursor")
	}
	resp, err := g.red.Endpoints.GetTopEndpointsCombined(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	}, limit, cur)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query top endpoints")
	}
	return toProtoTopEndpoints(resp), nil
}

func (g *grpcHandler) GetTopDBQueries(ctx context.Context, req *servicesv1.ServicePageRequest) (*servicesv1.PaginatedDBQueriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), 50, 200)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	cur, err := cursor.Decode[redendpoints.TopEndpointsCursor](req.Cursor)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid cursor")
	}
	resp, err := g.red.Endpoints.GetTopDBQueries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	}, limit, cur)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query top db queries")
	}
	return toProtoTopDBQueries(resp), nil
}

func (g *grpcHandler) GetOperationBaseline(ctx context.Context, req *servicesv1.OperationBaselineRequest) (*servicesv1.OperationBaselineResponse, error) {
	if req.Service == "" || req.Operation == "" {
		return nil, grpcerr.InvalidArgument(ctx, "service and operation are required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.red.Endpoints.GetOperationBaseline(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Service, req.Operation)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query operation baseline")
	}
	return &servicesv1.OperationBaselineResponse{
		Service:   resp.ServiceName,
		Operation: resp.OperationName,
		P50Ms:     resp.P50Ms,
		P95Ms:     resp.P95Ms,
		P99Ms:     resp.P99Ms,
		SpanCount: resp.SpanCount,
	}, nil
}

func (g *grpcHandler) GetRedByEndpoint(ctx context.Context, req *servicesv1.ServicePageRequest) (*servicesv1.EndpointRateSeriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), 20, 200)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	resp, err := g.red.Fleet.GetREDByEndpointTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	}, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query per-endpoint time series")
	}
	return toProtoEndpointRateSeries(resp), nil
}

func (g *grpcHandler) GetRequestRate(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.RequestRateSeriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.red.Fleet.GetRequestRateTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query request rate")
	}
	return toProtoRequestRateSeries(resp), nil
}

func (g *grpcHandler) GetRequestAndErrorRate(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.ServicePerformanceResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.red.Fleet.GetRequestAndErrorRateTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query request and error rate")
	}
	return toProtoServicePerformance(rows), nil
}

func (g *grpcHandler) GetLatencyPercentilesTimeseries(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.LatencyPercentilesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.red.Fleet.GetLatencyPercentilesTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query latency percentiles")
	}
	return toProtoLatencyPercentiles(rows), nil
}

func (g *grpcHandler) GetSaturationTimeseries(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.SaturationTimeseriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.red.Summary.GetServiceSaturationTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query service saturation")
	}
	return toProtoSaturationTimeseries(rows), nil
}

func (g *grpcHandler) GetStatusTimeseries(ctx context.Context, req *servicesv1.ServiceRangeRequest) (*servicesv1.StatusTimeseriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.red.Fleet.GetStatusTimeSeries(ctx, redshared.Filters{
		TenantID: contracts.TenantFrom(ctx).TenantID, StartMs: req.StartMs, EndMs: req.EndMs, Services: req.Services,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query status time series")
	}
	return toProtoStatusTimeseries(rows), nil
}
