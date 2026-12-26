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
	group.Get("/services/red/fleet-overview", h.GetFleetOverview)

	group.Get("/services/red/request-and-error-rate", h.GetRequestAndErrorRateTimeSeries)
	group.Get("/services/red/request-rate", h.GetRequestRateTimeSeries)
	group.Get("/services/red/status-timeseries", h.GetStatusTimeSeries)
	group.Get("/services/red/latency-percentiles-timeseries", h.GetLatencyPercentilesTimeSeries)
	group.Get("/services/red/red-by-endpoint", h.GetREDByEndpointTimeSeries)
	group.Get("/services/red/top-endpoints", h.GetTopEndpointsCombined)
	group.Get("/services/red/top-db-queries", h.GetTopDBQueriesCombined)

	group.Get("/services/red/summary", h.GetServiceSummary)
	group.Get("/services/red/saturation-timeseries", h.GetServiceSaturationTimeSeries)

	group.Get("/services/red/operation-baseline", h.GetOperationBaseline)
}
