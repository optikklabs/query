package kafka

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	"github.com/optikklabs/query/internal/modules/saturation/kafka/topology"
)

type Module struct {
	explorer *explorer.Service
	topology *topology.Service
	handler  *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	expSvc := explorer.NewService(explorer.NewRepository(nativeQuerier))
	topoSvc := topology.NewService(topology.NewRepository(nativeQuerier))
	return &Module{
		explorer: expSvc,
		topology: topoSvc,
		handler:  NewHandler(expSvc, topoSvc),
	}
}

func (m *Module) Name() string { return "saturation.kafka" }

func (m *Module) ExplorerService() *explorer.Service { return m.explorer }
func (m *Module) TopologyService() *topology.Service { return m.topology }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Get("/saturation/kafka/topics/throughput", m.handler.GetTopicThroughput)
	group.Get("/saturation/kafka/groups/partitions", m.handler.GetGroupPartitions)
	group.Get("/saturation/kafka/clients", m.handler.GetClients)
	group.Get("/saturation/kafka/topology", m.handler.GetTopology)
}
