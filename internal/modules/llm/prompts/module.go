package prompts

import (
	"database/sql"

	"github.com/go-chi/chi/v5"
)

type Module struct {
	handler *Handler
}

func NewModule(sqlDB *sql.DB) *Module {
	return &Module{handler: NewHandler(NewService(NewRepository(sqlDB)))}
}

func (m *Module) Name() string { return "llm.prompts" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/llm/prompts", m.handler.List)
	v1.Post("/llm/prompts", m.handler.Create)
	v1.Get("/llm/prompts/{name}", m.handler.Get)
	v1.Delete("/llm/prompts/{name}", m.handler.Delete)
	v1.Post("/llm/prompts/{name}/versions", m.handler.CreateVersion)
	v1.Patch("/llm/prompts/{name}/versions/{version}", m.handler.UpdateVersion)
}
