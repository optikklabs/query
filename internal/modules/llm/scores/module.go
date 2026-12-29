package scores

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn, writer ScoreWriter) *Module {
	svc := NewService(NewRepository(nativeQuerier), writer)
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "llm.scores" }

func (m *Module) Service() *Service { return m.svc }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/llm/scores", m.handler.Create)
	group.Get("/llm/scores/summary", m.handler.Summary)
}
