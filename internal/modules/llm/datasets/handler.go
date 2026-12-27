package datasets

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/contracts"
	httputil "github.com/optikklabs/query/internal/shared/httputil"
)

type addItemsResponse struct {
	Added int `json:"added"`
}

type Handler struct {
	svc        *Service
	experiment *ExperimentService
}

func NewHandler(svc *Service, experiment *ExperimentService) *Handler {
	return &Handler{svc: svc, experiment: experiment}
}

func (h *Handler) RunExperiment(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req RunExperimentRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	res, err := h.experiment.Run(r.Context(), httputil.Tenant(r).TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to run dataset experiment")
		return
	}
	httputil.RespondAccepted(w, r, res)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.List(r.Context(), httputil.Tenant(r).TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list datasets")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[DatasetSummary]{Items: res})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	res, err := h.svc.Get(r.Context(), httputil.Tenant(r).TenantID, id)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to load dataset")
		return
	}
	httputil.RespondOK(w, r, res)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateDatasetRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	tenant := httputil.Tenant(r)
	res, err := h.svc.Create(r.Context(), tenant.TenantID, tenant.UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create dataset")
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
		httputil.RespondServiceError(w, r, err, "Failed to delete dataset")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: id})
}

func (h *Handler) AddItems(w http.ResponseWriter, r *http.Request) {
	id, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}
	var req AddItemsRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	added, err := h.svc.AddItems(r.Context(), httputil.Tenant(r).TenantID, id, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to add dataset items")
		return
	}
	httputil.RespondOK(w, r, addItemsResponse{Added: added})
}
