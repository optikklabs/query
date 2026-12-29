package infrastructure

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	infrav1 "github.com/optikklabs/proto/gen/go/optikk/query/infra/v1"
	"github.com/optikklabs/query/internal/modules/infrastructure/containerdetail"
	"github.com/optikklabs/query/internal/modules/infrastructure/fleet"
	"github.com/optikklabs/query/internal/modules/infrastructure/hostdetail"
	"github.com/optikklabs/query/internal/modules/infrastructure/hosts"
	"github.com/optikklabs/query/internal/modules/infrastructure/nodes"
)

type services struct {
	containers *containerdetail.Service
	fleet      *fleet.Service
	hostDetail *hostdetail.Service
	hosts      *hosts.Service
	nodes      *nodes.Service
}

type Module struct {
	svcs    services
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svcs := services{
		containers: containerdetail.NewService(containerdetail.NewRepository(nativeQuerier)),
		fleet:      fleet.NewService(fleet.NewRepository(nativeQuerier)),
		hostDetail: hostdetail.NewService(hostdetail.NewRepository(nativeQuerier)),
		hosts:      hosts.NewService(hosts.NewRepository(nativeQuerier)),
		nodes:      nodes.NewService(nodes.NewRepository(nativeQuerier)),
	}
	return &Module{svcs: svcs, handler: newHandler(svcs)}
}

func (m *Module) Name() string { return "infrastructure" }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/infrastructure/cpu/avg", h.GetAvgCPU)
	group.Get("/infrastructure/memory/avg", h.GetAvgMemory)
	group.Get("/infrastructure/hosts", h.GetHosts)
	group.Get("/infrastructure/hosts/{host}/overview", h.GetHostOverview)
	group.Get("/infrastructure/hosts/{host}/series", h.GetHostSeries)
	group.Get("/infrastructure/pods/{pod}/overview", h.GetPodOverview)
	group.Get("/infrastructure/pods/{pod}/series", h.GetPodSeries)
	group.Get("/infrastructure/fleet/pods", h.GetFleetPods)
	group.Get("/infrastructure/nodes", h.GetInfrastructureNodes)
	group.Get("/infrastructure/nodes/summary", h.GetInfrastructureNodeSummary)
	group.Get("/infrastructure/nodes/{host}/services", h.GetInfrastructureNodeServices)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	infrav1.RegisterInfrastructureServiceServer(srv, newGRPCHandler(m.svcs))
}
