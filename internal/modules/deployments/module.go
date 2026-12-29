package deployments

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	deploymentsv1 "github.com/optikklabs/proto/gen/go/optikk/query/deployments/v1"
	"github.com/optikklabs/query/internal/modules/deployments/core"
)

type Module struct {
	svc     *core.Service
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svc := core.NewService(core.NewRepository(nativeQuerier))
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "deployments" }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/deployments", h.List)
	group.Get("/deployments/{service}/{version}", h.Compare)
	group.Get("/deployments/{service}/{version}/traffic", h.Traffic)
	group.Get("/deployments/{service}/{version}/errors", h.Errors)
	group.Get("/deployments/{service}/{version}/endpoints", h.Endpoints)
	group.Get("/deployments/{service}/{version}/dependencies", h.Dependencies)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	deploymentsv1.RegisterDeploymentsServiceServer(srv, newGRPCHandler(m.svc))
}
