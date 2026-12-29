package dashboards

import (
	dashboardsv1 "github.com/optikklabs/proto/gen/go/optikk/query/dashboards/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/dashboards/core"
)

func toProtoPage(p core.DashboardPageResponse) *dashboardsv1.DashboardPage {
	out := &dashboardsv1.DashboardPage{
		Id:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Icon:        p.Icon,
		IconColor:   p.IconColor,
		Tags:        p.Tags,
		IsFavorite:  p.IsFavorite,
		WidgetCount: int32(p.WidgetCount),
		CreatedAtMs: p.CreatedAtMs,
		UpdatedAtMs: p.UpdatedAtMs,
	}
	if p.Owner != nil {
		out.Owner = &dashboardsv1.DashboardOwner{Name: p.Owner.Name, Initials: p.Owner.Initials}
	}
	return out
}

func toProtoWidget(w core.WidgetResponse) *dashboardsv1.DashboardWidget {
	spec, _ := grpcutil.JSONToStruct(w.Spec)
	return &dashboardsv1.DashboardWidget{
		Id:          w.ID,
		PageId:      w.PageID,
		Spec:        spec,
		Position:    int32(w.Position),
		CreatedAtMs: w.CreatedAtMs,
		UpdatedAtMs: w.UpdatedAtMs,
	}
}
