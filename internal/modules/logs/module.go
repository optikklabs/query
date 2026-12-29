package logs

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	logsv1 "github.com/optikklabs/proto/gen/go/optikk/query/logs/v1"
	"github.com/optikklabs/query/internal/modules/logs/explorer"
	"github.com/optikklabs/query/internal/modules/logs/facets"
	"github.com/optikklabs/query/internal/modules/logs/logdetail"
	"github.com/optikklabs/query/internal/modules/logs/tracelogs"
	"github.com/optikklabs/query/internal/modules/logs/trends"
)

type services struct {
	explorer  *explorer.Service
	facets    *facets.Service
	logDetail *logdetail.Service
	traceLogs *tracelogs.Service
	trends    *trends.Service
}

type Module struct {
	svcs    services
	handler *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	svcs := services{
		explorer:  explorer.NewService(explorer.NewRepository(nativeQuerier)),
		facets:    facets.NewService(facets.NewRepository(nativeQuerier)),
		logDetail: logdetail.NewService(logdetail.NewRepository(nativeQuerier)),
		traceLogs: tracelogs.NewService(tracelogs.NewRepository(nativeQuerier)),
		trends:    trends.NewService(trends.NewRepository(nativeQuerier)),
	}
	return &Module{svcs: svcs, handler: newHandler(svcs)}
}

func (m *Module) Name() string { return "logs" }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Post("/logs/query", h.Query)
	group.Post("/logs/suggest", h.Suggest)
	group.Post("/logs/facets", h.Facets)
	group.Post("/logs/summary", h.Summary)
	group.Post("/logs/trend", h.Trend)
	group.Get("/logs/trace/{traceId}", h.GetByTrace)
	group.Get("/logs/{id}", h.GetByID)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	logsv1.RegisterLogsServiceServer(srv, newGRPCHandler(m.svcs))
}
