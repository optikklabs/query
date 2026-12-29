package dashboards

import (
	"context"
	"slices"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	dashboardsv1 "github.com/optikklabs/proto/gen/go/optikk/query/dashboards/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/dashboards/core"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	dashboardsv1.UnimplementedDashboardsServiceServer
	svc *core.Service
}

func newGRPCHandler(svc *core.Service) *grpcHandler { return &grpcHandler{svc: svc} }

func (g *grpcHandler) ListPages(ctx context.Context, req *dashboardsv1.ListPagesRequest) (*dashboardsv1.ListPagesResponse, error) {
	tenant := types.TenantFrom(ctx)
	limit, err := filterutil.Limit(int(req.Limit), defaultPageLimit, maxPageLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	q := core.ListPagesQuery{
		ByName:      req.ByName,
		IncludeTags: req.IncludeTags,
		Search:      req.Search,
		Favorite:    req.Favorite,
		Tag:         req.Tag,
		Limit:       limit,
		Cursor:      req.Cursor,
	}
	if req.Mine {
		id := tenant.UserID
		q.OwnerID = &id
	}
	res, err := g.svc.ListPages(ctx, tenant.TenantID, q)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list dashboard pages")
	}
	results := make([]*dashboardsv1.DashboardPage, len(res.Results))
	for i, p := range res.Results {
		results[i] = toProtoPage(p)
	}
	var tagCounts map[string]int32
	if len(res.TagCounts) > 0 {
		tagCounts = make(map[string]int32, len(res.TagCounts))
		for k, v := range res.TagCounts {
			tagCounts[k] = int32(v)
		}
	}
	return &dashboardsv1.ListPagesResponse{
		Results:   results,
		TagCounts: tagCounts,
		Total:     int32(res.Total),
		PageInfo:  grpcutil.PageInfoToProto(res.PageInfo),
	}, nil
}

func (g *grpcHandler) GetPage(ctx context.Context, req *dashboardsv1.GetPageRequest) (*dashboardsv1.DashboardPageDetail, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	res, err := g.svc.GetPageDetail(ctx, types.TenantFrom(ctx).TenantID, req.Id)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load dashboard page")
	}
	widgets := make([]*dashboardsv1.DashboardWidget, len(res.Widgets))
	for i, w := range res.Widgets {
		widgets[i] = toProtoWidget(w)
	}
	return &dashboardsv1.DashboardPageDetail{
		Page:    toProtoPage(res.DashboardPageResponse),
		Widgets: widgets,
	}, nil
}

func (g *grpcHandler) CreatePage(ctx context.Context, req *dashboardsv1.CreatePageRequest) (*dashboardsv1.DashboardPage, error) {
	tenant := types.TenantFrom(ctx)
	widgets := make([]core.CreateWidgetRequest, len(req.Widgets))
	for i, w := range req.Widgets {
		spec, err := grpcutil.StructToJSON(w.Spec)
		if err != nil {
			return nil, grpcerr.InvalidArgument(ctx, "invalid widget spec")
		}
		widgets[i] = core.CreateWidgetRequest{Spec: spec, Position: int(w.Position)}
	}
	res, err := g.svc.CreatePage(ctx, tenant.TenantID, tenant.UserID, core.CreatePageRequest{
		Widgets:     widgets,
		Name:        req.Name,
		Description: req.Description,
		Icon:        req.Icon,
		IconColor:   req.IconColor,
		Tags:        req.Tags,
		IsFavorite:  req.IsFavorite,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create dashboard page")
	}
	return toProtoPage(res), nil
}

func (g *grpcHandler) UpdatePage(ctx context.Context, req *dashboardsv1.UpdatePageRequest) (*dashboardsv1.DashboardPage, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	var patch core.UpdatePageRequest
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) > 0 {
		for _, p := range paths {
			switch p {
			case "name":
				v := req.GetName()
				patch.Name = &v
			case "description":
				v := req.GetDescription()
				patch.Description = &v
			case "icon":
				v := req.GetIcon()
				patch.Icon = &v
			case "icon_color", "iconColor":
				v := req.GetIconColor()
				patch.IconColor = &v
			case "tags":
				tags := slices.Clone(req.Tags)
				if tags == nil {
					tags = []string{}
				}
				patch.Tags = &tags
			case "is_favorite", "isFavorite":
				v := req.GetIsFavorite()
				patch.IsFavorite = &v
			}
		}
	} else {
		patch.Name = req.Name
		patch.Description = req.Description
		patch.Icon = req.Icon
		patch.IconColor = req.IconColor
		patch.IsFavorite = req.IsFavorite
		if req.Tags != nil {
			tags := slices.Clone(req.Tags)
			patch.Tags = &tags
		}
	}

	tenant := types.TenantFrom(ctx)
	res, err := g.svc.UpdatePage(ctx, tenant.TenantID, tenant.UserID, req.Id, patch)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update dashboard page")
	}
	return toProtoPage(res), nil
}

func (g *grpcHandler) DeletePage(ctx context.Context, req *dashboardsv1.DeletePageRequest) (*commonv1.DeletedResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.DeletePage(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete dashboard page")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}

func (g *grpcHandler) CreateWidget(ctx context.Context, req *dashboardsv1.CreateWidgetRequest) (*dashboardsv1.DashboardWidget, error) {
	if req.PageId <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid pageId")
	}
	spec, err := grpcutil.StructToJSON(req.Spec)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid widget spec")
	}
	res, err := g.svc.CreateWidget(ctx, types.TenantFrom(ctx).TenantID, req.PageId, core.CreateWidgetRequest{
		Spec:     spec,
		Position: int(req.Position),
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create dashboard widget")
	}
	return toProtoWidget(res), nil
}

func (g *grpcHandler) UpdateWidget(ctx context.Context, req *dashboardsv1.UpdateWidgetRequest) (*dashboardsv1.DashboardWidget, error) {
	if req.PageId <= 0 || req.WidgetId <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid pageId or widgetId")
	}
	spec, err := grpcutil.StructToJSON(req.Spec)
	if err != nil {
		return nil, grpcerr.InvalidArgument(ctx, "invalid widget spec")
	}
	res, err := g.svc.UpdateWidget(ctx, types.TenantFrom(ctx).TenantID, req.PageId, req.WidgetId, core.UpdateWidgetRequest{
		Spec:     spec,
		Position: int(req.Position),
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update dashboard widget")
	}
	return toProtoWidget(res), nil
}

func (g *grpcHandler) DeleteWidget(ctx context.Context, req *dashboardsv1.DeleteWidgetRequest) (*commonv1.DeletedResponse, error) {
	if req.PageId <= 0 || req.WidgetId <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid pageId or widgetId")
	}
	if err := g.svc.DeleteWidget(ctx, types.TenantFrom(ctx).TenantID, req.PageId, req.WidgetId); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete dashboard widget")
	}
	return &commonv1.DeletedResponse{Deleted: req.WidgetId}, nil
}
