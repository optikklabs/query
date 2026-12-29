package notifications

import (
	notificationsv1 "github.com/optikklabs/proto/gen/go/optikk/query/notifications/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
)

func toProtoIntegrations(entries []IntegrationCatalogEntry) *notificationsv1.IntegrationsResponse {
	items := make([]*notificationsv1.IntegrationEntry, len(entries))
	for i, e := range entries {
		items[i] = &notificationsv1.IntegrationEntry{
			Id:     e.ID,
			Name:   e.Name,
			Desc:   e.Desc,
			Status: e.Status,
			Count:  int32(e.Count),
			Color:  e.Color,
		}
	}
	return &notificationsv1.IntegrationsResponse{Items: items}
}

func toProtoChannel(c ChannelResponse) *notificationsv1.Channel {
	cfg, _ := grpcutil.JSONToStruct(c.Config)
	return &notificationsv1.Channel{
		Id:               c.ID,
		Type:             c.Type,
		Name:             c.Name,
		Config:           cfg,
		Status:           c.Status,
		UsedByCount:      int32(c.UsedByCount),
		LastUsedAtMs:     c.LastUsedAtMs,
		LastDeliveryAtMs: c.LastDeliveryAtMs,
		LastErrorText:    c.LastErrorText,
		CreatedAtMs:      c.CreatedAtMs,
	}
}

func toProtoPolicy(p PolicyResponse) *notificationsv1.Policy {
	actions, _ := grpcutil.JSONToList(p.Actions)
	return &notificationsv1.Policy{
		Id:           p.ID,
		Name:         p.Name,
		MatchDsl:     p.MatchDSL,
		Actions:      actions,
		Hits_30D:     int32(p.Hits30d),
		LastUsedAtMs: p.LastUsedAtMs,
		Enabled:      p.Enabled,
		Position:     int32(p.Position),
		CreatedAtMs:  p.CreatedAtMs,
	}
}

func toProtoTemplate(t TemplateResponse) *notificationsv1.Template {
	return &notificationsv1.Template{
		Id:          t.ID,
		Name:        t.Name,
		Description: t.Description,
		Body:        t.Body,
		UsedCount:   int32(t.UsedCount),
		CreatedAtMs: t.CreatedAtMs,
	}
}
