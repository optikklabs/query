package monitors

import (
	"database/sql"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	monitorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/monitors/v1"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
)

type Module struct {
	svc     *Service
	queries query.Registry
	handler *Handler
}

func NewModule(sqlDB *sql.DB, chConn clickhouse.Conn) *Module {
	svc := NewService(NewRepository(sqlDB), chConn)
	queries := query.NewRegistry(chConn)
	return &Module{
		svc:     svc,
		queries: queries,
		handler: NewHandler(svc, queries),
	}
}

func (m *Module) Name() string { return "alerting.monitors" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/monitors", m.handler.List)
	v1.Post("/monitors", m.handler.Create)
	v1.Get("/monitors/activity", m.handler.Activity)
	v1.Get("/monitors/{id}", m.handler.Get)
	v1.Patch("/monitors/{id}", m.handler.Update)
	v1.Delete("/monitors/{id}", m.handler.Delete)
	v1.Post("/monitors/{id}/ack", m.handler.Ack)
	v1.Post("/monitors/{id}/mute", m.handler.Mute)
	v1.Post("/monitors/{id}/unmute", m.handler.Unmute)
	v1.Post("/monitors/{id}/test", m.handler.Test)
	v1.Get("/monitors/{id}/events", m.handler.Events)
	v1.Get("/monitors/{id}/series", m.handler.Series)
	v1.Get("/monitors/{id}/status-timeline", m.handler.StatusTimeline)
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	monitorsv1.RegisterMonitorsServiceServer(srv, newGRPCHandler(m.svc, m.queries))
}
