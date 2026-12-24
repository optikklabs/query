package redfleet

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/services/redfleet/repository"
	"github.com/optikklabs/query/internal/modules/services/redfleet/service"
)

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	return &Module{
		handler: &Handler{Service: service.NewService(repository.NewRepository(nativeQuerier))},
	}
}

type Module struct {
	handler *Handler
}

func (m *Module) Name() string { return "services.redfleet" }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/spans/red/fleet-overview", h.GetFleetOverview)

	group.Get("/spans/red/request-and-error-rate", h.GetRequestAndErrorRateTimeSeries)
	group.Get("/spans/red/request-rate", h.GetRequestRateTimeSeries)
	group.Get("/spans/red/status-timeseries", h.GetStatusTimeSeries)
	group.Get("/spans/red/latency-percentiles-timeseries", h.GetLatencyPercentilesTimeSeries)
	group.Get("/spans/red/red-by-endpoint", h.GetREDByEndpointTimeSeries)
	group.Get("/spans/red/top-endpoints", h.GetTopEndpointsCombined)
	group.Get("/spans/red/top-db-queries", h.GetTopDBQueriesCombined)

	group.Get("/spans/red/summary", h.GetServiceSummary)
	group.Get("/spans/red/saturation-timeseries", h.GetServiceSaturationTimeSeries)

	group.Get("/spans/red/operation-baseline", h.GetOperationBaseline)
}
