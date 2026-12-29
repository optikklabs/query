package errors

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	errorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/errors/v1"
	"github.com/optikklabs/query/internal/modules/services/errors/explorer"
	"github.com/optikklabs/query/internal/modules/services/errors/groups"
)

type services struct {
	explorer *explorer.Service
	groups   *groups.Service
}

type Module struct {
	svcs    services
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svcs := services{
		explorer: explorer.NewService(explorer.NewRepository(nativeQuerier)),
		groups:   groups.NewService(groups.NewRepository(nativeQuerier)),
	}
	return &Module{svcs: svcs, handler: newHandler(svcs)}
}

func (m *Module) Name() string { return "services.errors" }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/errors/service-error-rate", h.GetServiceErrorRate)
	group.Post("/errors/groups/query", h.QueryErrorGroups)
	group.Post("/errors/facets", h.QueryErrorFacets)
	group.Post("/errors/overview", h.QueryErrorOverview)
	group.Get("/errors/groups/{groupId}", h.GetErrorGroupDetail)
	group.Get("/errors/groups/{groupId}/traces", h.GetErrorGroupTraces)
	group.Get("/errors/groups/{groupId}/timeseries", h.GetErrorGroupTimeseries)
	group.Get("/errors/groups/{groupId}/latest-occurrence", h.GetErrorGroupLatestOccurrence)
	group.Get("/errors/groups/{groupId}/facets", h.GetErrorGroupFacets)
	group.Get("/errors/hotspot", h.GetErrorHotspot)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	errorsv1.RegisterErrorsServiceServer(srv, newGRPCHandler(m.svcs))
}
