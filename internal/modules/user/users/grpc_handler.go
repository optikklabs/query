package users

import (
	"context"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	usersv1 "github.com/optikklabs/proto/gen/go/optikk/query/users/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	types "github.com/optikklabs/query/internal/shared/contracts"
)

type grpcHandler struct {
	usersv1.UnimplementedUsersServiceServer
	svc *Service
}

func newGRPCHandler(svc *Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) ListUsers(ctx context.Context, _ *commonv1.Empty) (*usersv1.ListUsersResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	items, err := g.svc.ListUsers(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list users")
	}
	out := make([]*usersv1.UserResponse, len(items))
	for i, u := range items {
		out[i] = toProtoUser(u)
	}
	return &usersv1.ListUsersResponse{Items: out}, nil
}

func (g *grpcHandler) CreateUser(ctx context.Context, req *usersv1.CreateUserRequest) (*usersv1.UserResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	u, err := g.svc.CreateUser(ctx, CreateUserRequest{
		Email:    req.Email,
		Name:     req.Name,
		Role:     req.Role,
		Password: req.Password,
	}, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create user")
	}
	return toProtoUser(u), nil
}

func (g *grpcHandler) UpdateUserRole(ctx context.Context, req *usersv1.UpdateUserRoleRequest) (*usersv1.UserResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	u, err := g.svc.SetUserRole(ctx, req.Id, types.TenantFrom(ctx).TenantID, req.Role)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update user role")
	}
	return toProtoUser(u), nil
}

func (g *grpcHandler) RemoveUser(ctx context.Context, req *usersv1.RemoveUserRequest) (*commonv1.DeletedResponse, error) {
	if err := grpcerr.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.RemoveUser(ctx, req.Id, types.TenantFrom(ctx).TenantID); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to remove user")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}
