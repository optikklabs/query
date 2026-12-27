package users

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	Service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{Service: service}
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)

	var req CreateUserRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	user, err := h.Service.CreateUser(r.Context(), req, tenant.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create user")
		return
	}
	httputil.RespondOK(w, r, user)
}

func (h *Handler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)

	userID, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}

	var req UpdateRoleRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	user, err := h.Service.SetUserRole(r.Context(), userID, tenant.TenantID, req.Role)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to update user role")
		return
	}
	httputil.RespondOK(w, r, user)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)

	users, err := h.Service.ListUsers(r.Context(), tenant.TenantID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list users")
		return
	}
	httputil.RespondOK(w, r, contracts.ItemsResponse[UserResponse]{Items: users})
}

func (h *Handler) RemoveUser(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)

	userID, ok := httputil.ParseIDParam(w, r, "id")
	if !ok {
		return
	}

	if err := h.Service.RemoveUser(r.Context(), userID, tenant.TenantID); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to remove user")
		return
	}
	httputil.RespondOK(w, r, contracts.DeletedResponse[int64]{Deleted: userID})
}
