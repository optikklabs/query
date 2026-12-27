package prompts

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.List(r.Context(), httputil.Tenant(r).TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list prompts")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[PromptSummary]{Items: res})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Get(r.Context(), httputil.Tenant(r).TenantID, chi.URLParam(r, "name"))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load prompt")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreatePromptRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	tenant := httputil.Tenant(r)
	res, err := h.svc.Create(r.Context(), tenant.TenantID, tenant.UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create prompt")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) CreateVersion(w http.ResponseWriter, r *http.Request) {
	var req CreateVersionRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	tenant := httputil.Tenant(r)
	res, err := h.svc.AddVersion(r.Context(), tenant.TenantID, tenant.UserID, chi.URLParam(r, "name"), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create prompt version")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) UpdateVersion(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || version <= 0 {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "invalid version", nil)
		return
	}
	var req UpdateVersionRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.svc.SetVersionStatus(r.Context(), httputil.Tenant(r).TenantID, chi.URLParam(r, "name"), version, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update prompt version")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.svc.Delete(r.Context(), httputil.Tenant(r).TenantID, name); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to delete prompt")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[string]{Deleted: name})
}
