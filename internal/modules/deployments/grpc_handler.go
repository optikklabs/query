package deployments

import (
	"context"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	deploymentsv1 "github.com/optikklabs/proto/gen/go/optikk/query/deployments/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/modules/deployments/core"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	deploymentsv1.UnimplementedDeploymentsServiceServer
	svc *core.Service
}

func newGRPCHandler(svc *core.Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) ListDeployments(ctx context.Context, req *commonv1.TimeRange) (*deploymentsv1.ListDeploymentsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svc.List(ctx, core.ListRequest{
		TenantID: contracts.TenantFrom(ctx).TenantID,
		StartMs:  req.StartMs,
		EndMs:    req.EndMs,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query deployments")
	}
	return toProtoListDeployments(resp), nil
}

func (g *grpcHandler) detailReq(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (core.DetailRequest, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return core.DetailRequest{}, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), defaultDetailLimit, maxDetailLimit)
	if err != nil {
		return core.DetailRequest{}, grpcerr.FromService(ctx, err, "invalid limit")
	}
	env := ""
	envSet := req.Environment != nil
	if envSet {
		env = *req.Environment
	}
	return core.DetailRequest{
		ListRequest: core.ListRequest{
			TenantID: contracts.TenantFrom(ctx).TenantID,
			StartMs:  req.StartMs,
			EndMs:    req.EndMs,
		},
		Service:        req.Service,
		Version:        req.Version,
		Environment:    env,
		EnvironmentSet: envSet,
		Limit:          limit,
	}, nil
}

func (g *grpcHandler) GetDeploymentComparison(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (*deploymentsv1.CompareResponse, error) {
	d, err := g.detailReq(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svc.Compare(ctx, d)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to compare deployment")
	}
	return toProtoCompare(resp), nil
}

func (g *grpcHandler) GetDeploymentTraffic(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (*deploymentsv1.TrafficResponse, error) {
	d, err := g.detailReq(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svc.Traffic(ctx, d)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query deployment traffic")
	}
	return toProtoTraffic(resp), nil
}

func (g *grpcHandler) GetDeploymentErrors(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (*deploymentsv1.ErrorChangesResponse, error) {
	d, err := g.detailReq(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svc.Errors(ctx, d)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query deployment errors")
	}
	return toProtoErrorChanges(resp), nil
}

func (g *grpcHandler) GetDeploymentEndpoints(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (*deploymentsv1.DimensionDiffResponse, error) {
	d, err := g.detailReq(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svc.Endpoints(ctx, d)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query deployment endpoints")
	}
	return toProtoDimensionDiff(resp), nil
}

func (g *grpcHandler) GetDeploymentDependencies(ctx context.Context, req *deploymentsv1.DeploymentDetailRequest) (*deploymentsv1.DimensionDiffResponse, error) {
	d, err := g.detailReq(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svc.Dependencies(ctx, d)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query deployment dependencies")
	}
	return toProtoDimensionDiff(resp), nil
}
