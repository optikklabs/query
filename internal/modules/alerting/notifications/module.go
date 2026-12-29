package notifications

import (
	"database/sql"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	notificationsv1 "github.com/optikklabs/proto/gen/go/optikk/query/notifications/v1"
	"github.com/optikklabs/query/internal/modules/alerting/shared/dispatch"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(sqlDB *sql.DB) *Module {
	svc := NewService(NewRepository(sqlDB), dispatch.NewDefaultDispatcher())
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "alerting.notifications" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Route("/notifications", func(r chi.Router) {
		r.Get("/integrations", m.handler.ListIntegrations)

		r.Get("/channels", m.handler.ListChannels)
		r.Post("/channels", m.handler.CreateChannel)
		r.Patch("/channels/{id}", m.handler.UpdateChannel)
		r.Delete("/channels/{id}", m.handler.DeleteChannel)
		r.Post("/channels/{id}/test", m.handler.TestChannel)

		r.Get("/policies", m.handler.ListPolicies)
		r.Post("/policies", m.handler.CreatePolicy)
		r.Patch("/policies/{id}", m.handler.UpdatePolicy)
		r.Delete("/policies/{id}", m.handler.DeletePolicy)

		r.Get("/templates", m.handler.ListTemplates)
		r.Post("/templates", m.handler.CreateTemplate)
		r.Patch("/templates/{id}", m.handler.UpdateTemplate)
		r.Delete("/templates/{id}", m.handler.DeleteTemplate)
	})
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	notificationsv1.RegisterNotificationsServiceServer(srv, newGRPCHandler(m.svc))
}
