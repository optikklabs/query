package device

import (
	"errors"
	"net/http"
	"strings"

	"github.com/optikklabs/query/internal/modules/user/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	Service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{Service: service}
}

func (h *Handler) DeviceCode(w http.ResponseWriter, r *http.Request) {
	var req DeviceCodeRequest
	if r.ContentLength != 0 && !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.StartDeviceAuth(r.Context(), req.DeviceName, httputil.ClientIP(r))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to start device authorization")
		return
	}
	httputil.RespondOK(w, resp)
}

func (h *Handler) DeviceToken(w http.ResponseWriter, r *http.Request) {
	var req DeviceTokenRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	session, err := h.Service.PollDeviceToken(r.Context(), strings.TrimSpace(req.DeviceCode), httputil.ClientIP(r))
	switch {
	case err == nil:
		httputil.RespondOK(w, DeviceTokenResponse{Status: "complete", Session: &session})
	case errors.Is(err, ErrDeviceAuthPending):
		httputil.RespondOK(w, DeviceTokenResponse{Status: "authorization_pending"})
	case errors.Is(err, ErrDeviceSlowDown):
		httputil.RespondOK(w, DeviceTokenResponse{Status: "slow_down"})
	case errors.Is(err, ErrDeviceAccessDenied):
		httputil.RespondOK(w, DeviceTokenResponse{Status: "access_denied"})
	case errors.Is(err, ErrDeviceExpired):
		httputil.RespondOK(w, DeviceTokenResponse{Status: "expired_token"})
	default:
		httputil.RespondServiceError(w, r, err, "Failed to poll device token")
	}
}

func (h *Handler) DeviceLookup(w http.ResponseWriter, r *http.Request) {
	userCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("userCode")))
	if userCode == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "userCode is required", nil)
		return
	}
	resp, err := h.Service.LookupPendingDevice(r.Context(), userCode)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to look up device code")
		return
	}
	httputil.RespondOK(w, resp)
}

func (h *Handler) DeviceApprove(w http.ResponseWriter, r *http.Request) {
	var req DeviceApproveRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	userCode := strings.ToUpper(strings.TrimSpace(req.UserCode))
	if err := h.Service.ApproveDeviceCode(r.Context(), userCode, httputil.Tenant(r).UserID); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to approve device")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Device approved. Return to your terminal."})
}

func (h *Handler) DeviceDeny(w http.ResponseWriter, r *http.Request) {
	var req DeviceApproveRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	userCode := strings.ToUpper(strings.TrimSpace(req.UserCode))
	if err := h.Service.DenyDeviceCode(r.Context(), userCode, httputil.Tenant(r).UserID); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to deny device")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Device sign-in denied."})
}
