package evaluators

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/contracts"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	res, err := h.svc.List(r.Context(), httputil.Tenant(r).TenantID, startMs, endMs)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list evaluators")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[Evaluator]{Items: res})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req UpsertRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	tenant := httputil.Tenant(r)
	res, err := h.svc.Create(r.Context(), tenant.TenantID, tenant.UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create evaluator")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req UpsertRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.Update(r.Context(), httputil.Tenant(r).TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update evaluator")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), httputil.Tenant(r).TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete evaluator")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}
