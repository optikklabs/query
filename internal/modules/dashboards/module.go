package dashboards

import (
	"database/sql"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	handler *Handler
}

func NewModule(sqlDB *sql.DB) *Module {
	repo := NewRepository(sqlDB)
	svc := NewService(repo)
	return &Module{handler: NewHandler(svc)}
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
