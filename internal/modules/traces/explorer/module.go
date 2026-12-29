package explorer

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

func (m *Module) Name() string { return "traces.explorer" }

func (m *Module) Service() *Service { return m.svc }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/traces/query", m.handler.Query)
	group.Post("/traces/facets", m.handler.QueryFacets)
	group.Post("/traces/trend", m.handler.QueryTrend)
	group.Post("/traces/suggest", m.handler.Suggest)
}
