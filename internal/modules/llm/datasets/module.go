package datasets

import (
	"database/sql"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	handler    *Handler
	experiment *ExperimentService
}

func NewModule(sqlDB *sql.DB, keys KeyResolver, completer Completer) *Module {
	repo := NewRepository(sqlDB)
	experiment := NewExperimentService(repo, keys, completer)
	return &Module{handler: NewHandler(NewService(repo), experiment), experiment: experiment}
}

func (m *Module) Name() string { return "llm.datasets" }

func (m *Module) Start() {}

func (m *Module) Stop() error {
	return m.experiment.Stop()
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/llm/datasets", m.handler.List)
	v1.Post("/llm/datasets", m.handler.Create)
	v1.Get("/llm/datasets/{id}", m.handler.Get)
	v1.Delete("/llm/datasets/{id}", m.handler.Delete)
	v1.Post("/llm/datasets/{id}/items", m.handler.AddItems)
	v1.Post("/llm/datasets/{id}/runs", m.handler.RunExperiment)
}
