package ingestion

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	ingestionv1 "github.com/optikklabs/proto/gen/go/optikk/query/ingestion/v1"
	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/modules/ingestion/core"
)

type Module struct {
	svc     *core.Service
	handler *Handler
}

func NewModule(db clickhouse.Conn, billing config.BillingConfig) *Module {
	svc := core.NewService(core.NewRepository(db), core.NewConfig(billing))
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "ingestion" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Get("/ingestion/verify", m.handler.Verify)
	group.Get("/ingestion/overview", m.handler.Overview)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	ingestionv1.RegisterIngestionServiceServer(srv, newGRPCHandler(m.svc))
}
