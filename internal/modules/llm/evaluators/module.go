package evaluators

import (
	"database/sql"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
)

type Module struct {
	handler *Handler
}

func NewModule(sqlDB *sql.DB, ch clickhouse.Conn) *Module {
	return &Module{handler: NewHandler(NewService(NewRepository(sqlDB, ch)))}
}

func (m *Module) Name() string { return "llm.evaluators" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/llm/evaluators", m.handler.List)
	v1.Post("/llm/evaluators", m.handler.Create)
	v1.Patch("/llm/evaluators/{id}", m.handler.Update)
	v1.Delete("/llm/evaluators/{id}", m.handler.Delete)
}
