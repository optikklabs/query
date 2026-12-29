package metrics

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	metricsv1 "github.com/optikklabs/proto/gen/go/optikk/query/metrics/v1"
	"github.com/optikklabs/query/internal/modules/metrics/core"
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

func (m *Module) Name() string { return "metrics.explorer" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Route("/metrics", func(r chi.Router) {
		r.Get("/names", m.handler.ListMetricNames)
		r.Get("/{metricName}/tags", m.handler.ListTags)
		r.Post("/explorer/query", m.handler.Query)
	})
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	metricsv1.RegisterMetricsServiceServer(srv, newGRPCHandler(m.svc))
}
