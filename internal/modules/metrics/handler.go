package metrics

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/metrics/core"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *core.Service
}

func NewHandler(svc *core.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListMetricNames(w http.ResponseWriter, r *http.Request) {
	tenantID := httputil.Tenant(r).TenantID
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	search := r.URL.Query().Get("search")
	limit, ok := httputil.QueryLimit(w, r, 0, core.MaxMetricNamesLimit)
	if !ok {
		return
	}

	entries, err := h.svc.ListMetricNames(r.Context(), tenantID, startMs, endMs, search, limit)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list metric names")
		return
	}

	httputil.RespondOK(w, r, contracts.ItemsResponse[core.MetricNameEntry]{Items: entries})
}

func (h *Handler) ListTags(w http.ResponseWriter, r *http.Request) {
	tenantID := httputil.Tenant(r).TenantID
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	metricName := chi.URLParam(r, "metricName")
	if metricName == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "metricName is required", nil)
		return
	}
	tagKey := r.URL.Query().Get("tagKey")

	tags, err := h.svc.ListTags(r.Context(), tenantID, startMs, endMs, metricName, tagKey)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list tags")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[core.TagEntry]{Items: tags})
}

func (h *Handler) Query(w http.ResponseWriter, r *http.Request) {
	var req core.QueryRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := core.ValidateQueryRequest(req); err != nil {
		httputil.RespondServiceError(w, r, err, "invalid explorer query")
		return
	}

	tenantID := httputil.Tenant(r).TenantID
	result, err := h.svc.Query(r.Context(), tenantID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to execute explorer query")
		return
	}
	httputil.RespondOK(w, r, result)
}
