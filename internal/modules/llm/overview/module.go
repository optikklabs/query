package overview

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svc := NewService(NewRepository(nativeQuerier))
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "llm" }

func (m *Module) Service() *Service { return m.svc }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/llm/overview", h.Overview)
	group.Get("/llm/models", h.Models)
}
