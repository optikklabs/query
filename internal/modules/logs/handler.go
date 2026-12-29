package logs

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/logs/explorer"
	"github.com/optikklabs/query/internal/modules/logs/facets"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/modules/logs/trends"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

const (
	defaultTraceLogsLimit = 1000
	maxTraceLogsLimit     = 5000
)

type Handler struct {
	svcs services
}

func newHandler(svcs services) *Handler { return &Handler{svcs: svcs} }

func (h *Handler) Query(w http.ResponseWriter, r *http.Request) {
	var req explorer.QueryRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.explorer.Query(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query logs")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) Suggest(w http.ResponseWriter, r *http.Request) {
	var req explorer.SuggestRequest
	if !httputil.BindSuggestRequest(w, r, &req, explorer.IsSuggestableScalarField) {
		return
	}
	resp, err := h.svcs.explorer.Suggest(r.Context(), req, httputil.Tenant(r).TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to fetch suggestions")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) Facets(w http.ResponseWriter, r *http.Request) {
	var req facets.FacetsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.facets.Facets(r.Context(), req.Filters)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query logs facets")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	var req trends.TrendsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	sum, err := h.svcs.trends.Summary(r.Context(), req.Filters)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query logs summary")
		return
	}
	httputil.RespondOK(w, r, sum)
}

func (h *Handler) Trend(w http.ResponseWriter, r *http.Request) {
	var req trends.TrendsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	tr, err := h.svcs.trends.Trend(r.Context(), req.Filters)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query logs trend")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[trends.TrendBucket]{Items: tr})
}

func (h *Handler) GetByTrace(w http.ResponseWriter, r *http.Request) {
	traceID := httputil.URLParamLower(r, "traceId")
	if traceID == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "trace id required", nil)
		return
	}
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultTraceLogsLimit, maxTraceLogsLimit)
	if !ok {
		return
	}
	rows, err := h.svcs.traceLogs.GetByTraceID(r.Context(), httputil.Tenant(r).TenantID, traceID, startMs, endMs, limit)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to fetch logs by trace")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[shared.Log]{Items: rows})
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "log id required", nil)
		return
	}
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	resp, err := h.svcs.logDetail.GetByID(r.Context(), httputil.Tenant(r).TenantID, id, startMs, endMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to fetch log")
		return
	}
	httputil.RespondOK(w, r, resp)
}
