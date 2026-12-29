package detail

import (
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/traces/detail/spandetail"
	"github.com/optikklabs/query/internal/modules/traces/detail/tracedetail"
)

type Module struct {
	traceSvc *tracedetail.Service
	spanSvc  *spandetail.Service
	handler  *Handler
}

func NewModule(nativeQuerier clickhouse.Conn) *Module {
	traceSvc := tracedetail.NewService(tracedetail.NewRepository(nativeQuerier))
	spanSvc := spandetail.NewService(spandetail.NewRepository(nativeQuerier))
	return &Module{
		traceSvc: traceSvc,
		spanSvc:  spanSvc,
		handler:  NewHandler(traceSvc, spanSvc),
	}
}

func (m *Module) Name() string { return "traces" }

func (m *Module) TraceService() *tracedetail.Service { return m.traceSvc }
func (m *Module) SpanService() *spandetail.Service   { return m.spanSvc }

func (m *Module) RegisterRoutes(group chi.Router) {
	h := m.handler
	group.Get("/traces/{traceId}", h.GetTraceDetail)
	group.Get("/traces/{traceId}/span-events", h.GetSpanEvents)
	group.Get("/traces/{traceId}/spans/{spanId}/attributes", h.GetSpanAttributes)
	group.Get("/traces/{traceId}/related", h.GetRelatedTraces)
}
