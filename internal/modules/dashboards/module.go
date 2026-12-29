package dashboards

import (
	"database/sql"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	dashboardsv1 "github.com/optikklabs/proto/gen/go/optikk/query/dashboards/v1"
	"github.com/optikklabs/query/internal/modules/dashboards/core"
)

type Module struct {
	svc     *core.Service
	handler *Handler
}

func NewModule(sqlDB *sql.DB) *Module {
	svc := core.NewService(core.NewRepository(sqlDB))
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "dashboards" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/dashboard-pages", m.handler.ListPages)
	v1.Post("/dashboard-pages", m.handler.CreatePage)
	v1.Get("/dashboard-pages/{id}", m.handler.GetPage)
	v1.Patch("/dashboard-pages/{id}", m.handler.UpdatePage)
	v1.Delete("/dashboard-pages/{id}", m.handler.DeletePage)
	v1.Post("/dashboard-pages/{id}/dashboards", m.handler.CreateWidget)
	v1.Patch("/dashboard-pages/{id}/dashboards/{widgetId}", m.handler.UpdateWidget)
	v1.Delete("/dashboard-pages/{id}/dashboards/{widgetId}", m.handler.DeleteWidget)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	dashboardsv1.RegisterDashboardsServiceServer(srv, newGRPCHandler(m.svc))
}
