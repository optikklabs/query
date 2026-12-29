package dashboards

import (
	"net/http"

	"github.com/optikklabs/query/internal/modules/dashboards/core"
	"github.com/optikklabs/query/internal/shared/contracts"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *core.Service
}

func NewHandler(svc *core.Service) *Handler {
	return &Handler{svc: svc}
}

const (
	defaultPageLimit = 50
	maxPageLimit     = 200
)

func (h *Handler) ListPages(w http.ResponseWriter, r *http.Request) {
	q, ok := parseListPagesQuery(w, r)
	if !ok {
		return
	}
	res, err := h.svc.ListPages(r.Context(), httputil.Tenant(r).TenantID, q)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list dashboard pages")
		return
	}
	httputil.RespondOK(w, r, res)
}

func parseListPagesQuery(w http.ResponseWriter, r *http.Request) (q core.ListPagesQuery, ok bool) {
	mine, ok := httputil.QueryBool(w, r, "mine")
	if !ok {
		return q, false
	}
	if mine != nil && *mine {
		id := httputil.Tenant(r).UserID
		q.OwnerID = &id
	}
	q.ByName = r.URL.Query().Get("sort") == "name"
	q.IncludeTags = r.URL.Query().Get("includeTags") == "true"
	q.Search = r.URL.Query().Get("q")
	q.Tag = r.URL.Query().Get("tag")
	favorite, ok := httputil.QueryBool(w, r, "favorite")
	if !ok {
		return q, false
	}
	q.Favorite = favorite != nil && *favorite
	if q.Limit, ok = httputil.QueryLimit(w, r, defaultPageLimit, maxPageLimit); !ok {
		return q, false
	}
	q.Cursor = r.URL.Query().Get("cursor")
	return q, true
}

func (h *Handler) GetPage(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetPageDetail(r.Context(), tenant.TenantID, id)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load dashboard page")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) CreatePage(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	var req core.CreatePageRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.CreatePage(r.Context(), tenant.TenantID, tenant.UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create dashboard page")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdatePage(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req core.UpdatePageRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.UpdatePage(r.Context(), tenant.TenantID, tenant.UserID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update dashboard page")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) DeletePage(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeletePage(r.Context(), tenant.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete dashboard page")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) CreateWidget(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	pageID, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req core.CreateWidgetRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.CreateWidget(r.Context(), tenant.TenantID, pageID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create dashboard widget")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdateWidget(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	pageID, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	widgetID, ok := httputil.ParseIDParam(w, r, "widgetId")
	if !ok {
		return
	}
	var req core.UpdateWidgetRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.UpdateWidget(r.Context(), tenant.TenantID, pageID, widgetID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update dashboard widget")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) DeleteWidget(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	pageID, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	widgetID, ok := httputil.ParseIDParam(w, r, "widgetId")
	if !ok {
		return
	}
	if err := h.svc.DeleteWidget(r.Context(), tenant.TenantID, pageID, widgetID); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete dashboard widget")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: widgetID})
}
