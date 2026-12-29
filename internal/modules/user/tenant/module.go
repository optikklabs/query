package tenant

import (
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	accountv1 "github.com/optikklabs/proto/gen/go/optikk/query/account/v1"
	"github.com/optikklabs/query/internal/infra/middleware"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(svc *Service) *Module {
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "user.tenant" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Get("/tenants/current/ingestion-endpoints", m.handler.IngestionEndpoints)
	group.Group(func(r chi.Router) {
		r.Use(middleware.RequireAdmin)
		r.Post("/settings/api-key/rotate", m.handler.RotateAPIKey)
		r.Post("/settings/api-key/revoke", m.handler.RevokeAPIKey)
		r.Post("/settings/tenant/deactivate", m.handler.DeactivateTenant)
	})
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	accountv1.RegisterAccountServiceServer(srv, newGRPCHandler(m.svc))
}
