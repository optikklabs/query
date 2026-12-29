package monitors

import (
	"net/http"
	"time"

	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
	"github.com/optikklabs/query/internal/shared/contracts"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc     *Service
	queries query.Registry
}

func NewHandler(svc *Service, queries query.Registry) *Handler {
	return &Handler{
		svc:     svc,
		queries: queries,
	}
}

const (
	defaultListLimit  = 50
	defaultEventLimit = 20
	maxListLimit      = 200
)

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q, ok := parseListQuery(w, r)
	if !ok {
		return
	}
	res, err := h.svc.List(r.Context(), httputil.Tenant(r).TenantID, q)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list monitors")
		return
	}
	httputil.RespondOK(w, r, res)
}

func parseListQuery(w http.ResponseWriter, r *http.Request) (q ListQuery, ok bool) {
	q.Search = r.URL.Query().Get("q")
	if q.Statuses, ok = httputil.QueryEnums(w, r, "status", models.Statuses); !ok {
		return q, false
	}
	if q.Type, ok = httputil.QueryEnum(w, r, "type", models.SupportedMonitorTypes); !ok {
		return q, false
	}
	if q.Priority, ok = httputil.QueryEnum(w, r, "priority", models.SupportedPriorities); !ok {
		return q, false
	}
	if q.Muted, ok = httputil.QueryBool(w, r, "muted"); !ok {
		return q, false
	}
	if q.Limit, ok = httputil.QueryLimit(w, r, defaultListLimit, maxListLimit); !ok {
		return q, false
	}
	q.Cursor = r.URL.Query().Get("cursor")
	return q, true
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	res, err := h.svc.GetByID(r.Context(), tenant.TenantID, id)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load monitor")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	var req CreateMonitorRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.Create(r.Context(), tenant.TenantID, tenant.UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create monitor")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req UpdateMonitorRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.Update(r.Context(), tenant.TenantID, tenant.UserID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update monitor")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), tenant.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete monitor")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) Ack(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Ack(r.Context(), tenant.TenantID, tenant.UserID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to acknowledge monitor")
		return
	}
	httputil.RespondOK(w, r, contracts.OKResponse{OK: true})
}

func (h *Handler) Mute(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req MuteRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := h.svc.Mute(r.Context(), tenant.TenantID, id, req.DurationSec); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to mute monitor")
		return
	}
	httputil.RespondOK(w, r, contracts.OKResponse{OK: true})
}

func (h *Handler) Unmute(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Unmute(r.Context(), tenant.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to unmute monitor")
		return
	}
	httputil.RespondOK(w, r, contracts.OKResponse{OK: true})
}

func (h *Handler) Test(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	res, err := h.svc.Test(r.Context(), tenant.TenantID, id, h.queries)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to test monitor")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Series(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	windowMs, ok := httputil.QueryInt64(w, r, "windowMs", time.Hour.Milliseconds())
	if !ok {
		return
	}
	res, err := h.svc.Series(r.Context(), tenant.TenantID, id, h.queries, windowMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load monitor series")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Events(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultEventLimit, maxListLimit)
	if !ok {
		return
	}
	res, err := h.svc.Events(r.Context(), tenant.TenantID, id, limit)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list monitor events")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[MonitorEventResponse]{Items: res})
}

func (h *Handler) Activity(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	since, ok := httputil.QueryInt64(w, r, "since", 0)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultEventLimit, maxListLimit)
	if !ok {
		return
	}
	res, err := h.svc.Activity(r.Context(), tenant.TenantID, since, limit)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load monitor activity")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[MonitorEventResponse]{Items: res})
}

func (h *Handler) StatusTimeline(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	windowMs, ok := httputil.QueryInt64(w, r, "windowMs", (24 * time.Hour).Milliseconds())
	if !ok {
		return
	}
	res, err := h.svc.StatusTimeline(r.Context(), tenant.TenantID, id, windowMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load monitor status timeline")
		return
	}
	httputil.RespondOK(w, r, res)
}
