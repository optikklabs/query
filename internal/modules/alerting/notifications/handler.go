package notifications

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/contracts"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListChannels(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	res, err := h.svc.ListChannels(r.Context(), t.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list notification channels")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[ChannelResponse]{Items: res})
}

func (h *Handler) CreateChannel(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	var req CreateChannelRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.CreateChannel(r.Context(), t.TenantID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create notification channel")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdateChannel(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req UpdateChannelRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.UpdateChannel(r.Context(), t.TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update notification channel")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteChannel(r.Context(), t.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete notification channel")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) TestChannel(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	res, err := h.svc.TestChannel(r.Context(), t.TenantID, id)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to test notification channel")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	res, err := h.svc.ListPolicies(r.Context(), t.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list notification policies")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[PolicyResponse]{Items: res})
}

func (h *Handler) CreatePolicy(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	var req CreatePolicyRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.CreatePolicy(r.Context(), t.TenantID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create notification policy")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req UpdatePolicyRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.UpdatePolicy(r.Context(), t.TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update notification policy")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) DeletePolicy(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeletePolicy(r.Context(), t.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete notification policy")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	res, err := h.svc.ListTemplates(r.Context(), t.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list notification templates")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[TemplateResponse]{Items: res})
}

func (h *Handler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	var req CreateTemplateRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.CreateTemplate(r.Context(), t.TenantID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create notification template")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdateTemplate(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req UpdateTemplateRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.UpdateTemplate(r.Context(), t.TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update notification template")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteTemplate(r.Context(), t.TenantID, id); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete notification template")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) ListIntegrations(w http.ResponseWriter, r *http.Request) {
	t := httputil.Tenant(r)
	res, err := h.svc.ListIntegrations(r.Context(), t.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list notification integrations")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[IntegrationCatalogEntry]{Items: res})
}
