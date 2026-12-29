package database

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/saturation/database/explorer"
	"github.com/optikklabs/query/internal/modules/saturation/database/latency"
	"github.com/optikklabs/query/internal/modules/saturation/database/querydetail"
	"github.com/optikklabs/query/internal/modules/saturation/database/queryexplorer"
	"github.com/optikklabs/query/internal/modules/saturation/database/queryperformance"
)

type Services struct {
	Explorer    *explorer.Service
	Latency     *latency.Service
	Patterns    *queryexplorer.Service
	Performance *queryperformance.Service
	Detail      *querydetail.Service
}

type Module struct {
	svcs    Services
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svcs := Services{
		Explorer:    explorer.NewService(explorer.NewRepository(nativeQuerier)),
		Latency:     latency.NewService(latency.NewRepository(nativeQuerier)),
		Patterns:    queryexplorer.NewService(queryexplorer.NewRepository(nativeQuerier)),
		Performance: queryperformance.NewService(queryperformance.NewRepository(nativeQuerier)),
		Detail:      querydetail.NewService(querydetail.NewRepository(nativeQuerier)),
	}
	return &Module{svcs: svcs, handler: NewHandler(svcs)}
}

func (m *Module) Name() string { return "saturation.database" }

func (m *Module) Services() Services { return m.svcs }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/saturation/datastores/systems", h.GetDatastoreSystems)
	group.Get("/saturation/database/latency/by-system", h.GetLatencyBySystem)
	group.Get("/saturation/database/query-performance/catalogue", h.GetQueryPerformanceCatalogue)
	group.Get("/saturation/database/query-performance/series", h.GetQueryPerformanceSeries)
	group.Post("/saturation/database/queries/query", h.QueryPatterns)
	group.Get("/saturation/database/query-detail/summary", h.GetSummary)
	group.Get("/saturation/database/query-detail/timeseries", h.GetTimeseries)
	group.Get("/saturation/database/query-detail/executions", h.GetExecutions)
}
