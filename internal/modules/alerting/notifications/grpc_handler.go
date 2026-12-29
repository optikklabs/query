package notifications

import (
	"context"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	notificationsv1 "github.com/optikklabs/proto/gen/go/optikk/query/notifications/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	types "github.com/optikklabs/query/internal/shared/contracts"
)

type grpcHandler struct {
	notificationsv1.UnimplementedNotificationsServiceServer
	svc *Service
}

func newGRPCHandler(svc *Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) ListIntegrations(ctx context.Context, _ *commonv1.Empty) (*notificationsv1.IntegrationsResponse, error) {
	res, err := g.svc.ListIntegrations(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list notification integrations")
	}
	return toProtoIntegrations(res), nil
}

func (g *grpcHandler) ListChannels(ctx context.Context, _ *commonv1.Empty) (*notificationsv1.ChannelsResponse, error) {
	res, err := g.svc.ListChannels(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list notification channels")
	}
	items := make([]*notificationsv1.Channel, len(res))
	for i, c := range res {
		items[i] = toProtoChannel(c)
	}
	return &notificationsv1.ChannelsResponse{Items: items}, nil
}

func (g *grpcHandler) CreateChannel(ctx context.Context, req *notificationsv1.CreateChannelRequest) (*notificationsv1.Channel, error) {
	cfg, err := grpcutil.StructToJSON(req.Config)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid channel config")
	}
	res, err := g.svc.CreateChannel(ctx, types.TenantFrom(ctx).TenantID, CreateChannelRequest{
		Type:   req.Type,
		Name:   req.Name,
		Config: cfg,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create notification channel")
	}
	return toProtoChannel(res), nil
}

func (g *grpcHandler) UpdateChannel(ctx context.Context, req *notificationsv1.UpdateChannelRequest) (*notificationsv1.Channel, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	cfg, err := grpcutil.StructToJSON(req.Config)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid channel config")
	}
	res, err := g.svc.UpdateChannel(ctx, types.TenantFrom(ctx).TenantID, req.Id, UpdateChannelRequest{
		Type:   req.Type,
		Name:   req.Name,
		Config: cfg,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update notification channel")
	}
	return toProtoChannel(res), nil
}

func (g *grpcHandler) DeleteChannel(ctx context.Context, req *notificationsv1.ResourceIDRequest) (*commonv1.DeletedResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.DeleteChannel(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete notification channel")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}

func (g *grpcHandler) TestChannel(ctx context.Context, req *notificationsv1.ResourceIDRequest) (*notificationsv1.TestChannelResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	res, err := g.svc.TestChannel(ctx, types.TenantFrom(ctx).TenantID, req.Id)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to test notification channel")
	}
	return &notificationsv1.TestChannelResponse{Ok: res.OK, ErrorText: res.ErrorText}, nil
}

func (g *grpcHandler) ListPolicies(ctx context.Context, _ *commonv1.Empty) (*notificationsv1.PoliciesResponse, error) {
	res, err := g.svc.ListPolicies(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list notification policies")
	}
	items := make([]*notificationsv1.Policy, len(res))
	for i, p := range res {
		items[i] = toProtoPolicy(p)
	}
	return &notificationsv1.PoliciesResponse{Items: items}, nil
}

func (g *grpcHandler) CreatePolicy(ctx context.Context, req *notificationsv1.CreatePolicyRequest) (*notificationsv1.Policy, error) {
	actions, err := grpcutil.ListToJSON(req.Actions)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid policy actions")
	}
	res, err := g.svc.CreatePolicy(ctx, types.TenantFrom(ctx).TenantID, CreatePolicyRequest{
		Name:     req.Name,
		MatchDSL: req.MatchDsl,
		Actions:  actions,
		Enabled:  req.Enabled,
		Position: grpcutil.Int32PtrToInt(req.Position),
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create notification policy")
	}
	return toProtoPolicy(res), nil
}

func (g *grpcHandler) UpdatePolicy(ctx context.Context, req *notificationsv1.UpdatePolicyRequest) (*notificationsv1.Policy, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	actions, err := grpcutil.ListToJSON(req.Actions)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid policy actions")
	}
	res, err := g.svc.UpdatePolicy(ctx, types.TenantFrom(ctx).TenantID, req.Id, UpdatePolicyRequest{
		Name:     req.Name,
		MatchDSL: req.MatchDsl,
		Actions:  actions,
		Enabled:  req.Enabled,
		Position: grpcutil.Int32PtrToInt(req.Position),
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update notification policy")
	}
	return toProtoPolicy(res), nil
}

func (g *grpcHandler) DeletePolicy(ctx context.Context, req *notificationsv1.ResourceIDRequest) (*commonv1.DeletedResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.DeletePolicy(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete notification policy")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}

func (g *grpcHandler) ListTemplates(ctx context.Context, _ *commonv1.Empty) (*notificationsv1.TemplatesResponse, error) {
	res, err := g.svc.ListTemplates(ctx, types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list notification templates")
	}
	items := make([]*notificationsv1.Template, len(res))
	for i, t := range res {
		items[i] = toProtoTemplate(t)
	}
	return &notificationsv1.TemplatesResponse{Items: items}, nil
}

func (g *grpcHandler) CreateTemplate(ctx context.Context, req *notificationsv1.CreateTemplateRequest) (*notificationsv1.Template, error) {
	res, err := g.svc.CreateTemplate(ctx, types.TenantFrom(ctx).TenantID, CreateTemplateRequest{
		Name:        req.Name,
		Description: req.Description,
		Body:        req.Body,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create notification template")
	}
	return toProtoTemplate(res), nil
}

func (g *grpcHandler) UpdateTemplate(ctx context.Context, req *notificationsv1.UpdateTemplateRequest) (*notificationsv1.Template, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	res, err := g.svc.UpdateTemplate(ctx, types.TenantFrom(ctx).TenantID, req.Id, UpdateTemplateRequest{
		Name:        req.Name,
		Description: req.Description,
		Body:        req.Body,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update notification template")
	}
	return toProtoTemplate(res), nil
}

func (g *grpcHandler) DeleteTemplate(ctx context.Context, req *notificationsv1.ResourceIDRequest) (*commonv1.DeletedResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.DeleteTemplate(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete notification template")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}
