package detail

import (
	"net/http"

	"github.com/optikklabs/query/internal/modules/traces/detail/spandetail"
	"github.com/optikklabs/query/internal/modules/traces/detail/tracedetail"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

const (
	defaultRelatedLimit = 10
	maxRelatedLimit     = 50
)

type Handler struct {
	traces *tracedetail.Service
	spans  *spandetail.Service
}

func NewHandler(traces *tracedetail.Service, spans *spandetail.Service) *Handler {
	return &Handler{traces: traces, spans: spans}
}

func traceScope(w http.ResponseWriter, r *http.Request) (tenantID int64, traceID string, startMs, endMs int64, ok bool) {
	traceID = httputil.URLParamLower(r, "traceId")
	if traceID == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "trace id required", nil)
		return 0, "", 0, 0, false
	}
	startMs, endMs, ok = httputil.ParseRequiredRange(w, r)
	return httputil.Tenant(r).TenantID, traceID, startMs, endMs, ok
}

func (h *Handler) GetTraceDetail(w http.ResponseWriter, r *http.Request) {
	tenantID, traceID, startMs, endMs, ok := traceScope(w, r)
	if !ok {
		return
	}
	detail, err := h.traces.GetTraceDetail(r.Context(), tenantID, traceID, startMs, endMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to fetch trace")
		return
	}
	httputil.RespondOK(w, r, detail)
}

func (h *Handler) GetSpanEvents(w http.ResponseWriter, r *http.Request) {
	tenantID, traceID, startMs, endMs, ok := traceScope(w, r)
	if !ok {
		return
	}
	events, err := h.spans.GetSpanEvents(r.Context(), tenantID, traceID, startMs, endMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query span events")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[spandetail.SpanEvent]{Items: events})
}

func (h *Handler) GetSpanAttributes(w http.ResponseWriter, r *http.Request) {
	tenantID, traceID, startMs, endMs, ok := traceScope(w, r)
	if !ok {
		return
	}
	spanID := httputil.URLParamLower(r, "spanId")
	if spanID == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "spanId is required", nil)
		return
	}
	attrs, err := h.spans.GetSpanAttributes(r.Context(), tenantID, traceID, spanID, startMs, endMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query span attributes")
		return
	}
	httputil.RespondOK(w, r, attrs)
}

func (h *Handler) GetRelatedTraces(w http.ResponseWriter, r *http.Request) {
	tenantID, traceID, startMs, endMs, ok := traceScope(w, r)
	if !ok {
		return
	}
	serviceName := r.URL.Query().Get("service")
	operationName := r.URL.Query().Get("operation")
	if serviceName == "" || operationName == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "service and operation are required", nil)
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultRelatedLimit, maxRelatedLimit)
	if !ok {
		return
	}
	rows, err := h.spans.GetRelatedTraces(r.Context(), tenantID, serviceName, operationName, startMs, endMs, traceID, limit)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query related traces")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[spandetail.RelatedTrace]{Items: rows})
}
