package tenant

import (
	"context"

	accountv1 "github.com/optikklabs/proto/gen/go/optikk/query/account/v1"
	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	types "github.com/optikklabs/query/internal/shared/contracts"
)

type grpcHandler struct {
	accountv1.UnimplementedAccountServiceServer
	svc *Service
}

func newGRPCHandler(svc *Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) GetIngestionEndpoints(context.Context, *commonv1.Empty) (*accountv1.IngestionEndpointsResponse, error) {
	ep := g.svc.IngestionEndpoints()
	return &accountv1.IngestionEndpointsResponse{
		Grpc:       ep.GRPC,
		Http:       ep.HTTP,
		HeaderName: ep.HeaderName,
	}, nil
}

func (g *grpcHandler) RotateAPIKey(ctx context.Context, _ *commonv1.Empty) (*accountv1.TenantResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	resp, err := g.svc.RotateAPIKey(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Unable to rotate api key")
	}
	return toProtoTenant(resp), nil
}

func (g *grpcHandler) RevokeAPIKey(ctx context.Context, _ *commonv1.Empty) (*accountv1.TenantResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	resp, err := g.svc.RevokeAPIKey(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Unable to revoke api key")
	}
	return toProtoTenant(resp), nil
}
