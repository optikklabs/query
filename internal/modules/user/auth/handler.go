package auth

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	Service *Service
	Tokens  *token.Service
}

func NewHandler(service *Service, tokens *token.Service) *Handler {
	return &Handler{
		Service: service,
		Tokens:  tokens,
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	response, refresh, err := h.Service.Login(r.Context(), req, httputil.ClientIP(r))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to login")
		return
	}
	h.Tokens.SetRefreshCookie(w, refresh)
	httputil.RespondOK(w, response)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	candidates := h.Tokens.RefreshCookieValues(r)
	if len(candidates) == 0 {
		slog.WarnContext(r.Context(), "AUTH_EVENT refresh_no_cookie",
			slog.String("ip", httputil.ClientIP(r)),
			slog.String("user_agent", r.UserAgent()))
		httputil.RespondErrorWithCause(w, r, http.StatusUnauthorized, errorcode.Unauthorized, "Missing refresh token", nil)
		return
	}

	response, newRefresh, err := h.Service.Refresh(r.Context(), candidates, httputil.ClientIP(r))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to refresh token")
		return
	}
	if newRefresh != "" {
		h.Tokens.SetRefreshCookie(w, newRefresh)
	}
	httputil.RespondOK(w, response)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	response := h.Service.Logout(r.Context(), httputil.Tenant(r), h.Tokens.RefreshCookieValues(r), httputil.ClientIP(r))
	h.Tokens.ClearRefreshCookie(w)
	httputil.RespondOK(w, response)
}

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := h.Service.ForgotPassword(r.Context(), req.Email); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to process forgot password request")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "If your email is registered, a password reset link has been sent."})
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := h.Service.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to reset password")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Password has been successfully reset."})
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	tenant := httputil.Tenant(r)

	var req ChangePasswordRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := h.Service.ChangePassword(r.Context(), tenant.UserID, req.CurrentPassword, req.NewPassword); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to change password")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Password changed successfully."})
}

func (h *Handler) CLIRefresh(w http.ResponseWriter, r *http.Request) {
	var req CLIRefreshRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.RefreshCLI(r.Context(), req.RefreshToken, SessionMeta{ClientIP: httputil.ClientIP(r)})
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to refresh CLI session")
		return
	}
	httputil.RespondOK(w, resp)
}

func (h *Handler) CLIRevoke(w http.ResponseWriter, r *http.Request) {
	var req CLIRevokeRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	if err := h.Service.RevokeCLIRefreshToken(r.Context(), req.RefreshToken); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to revoke CLI session")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Revoked"})
}

func (h *Handler) ListCLISessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := h.Service.ListCLISessions(r.Context(), httputil.Tenant(r).UserID)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to list CLI sessions")
		return
	}
	httputil.RespondOK(w, sessions)
}

func (h *Handler) RevokeCLISession(w http.ResponseWriter, r *http.Request) {
	familyID := chi.URLParam(r, "familyId")
	if familyID == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "familyId is required", nil)
		return
	}
	if err := h.Service.RevokeCLISession(r.Context(), httputil.Tenant(r).UserID, familyID); err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to revoke CLI session")
		return
	}
	httputil.RespondOK(w, shared.MessageResponse{Message: "Session revoked"})
}

func (h *Handler) CLIAuthorize(w http.ResponseWriter, r *http.Request) {
	var req CLIAuthorizeRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.AuthorizeCLI(r.Context(), httputil.Tenant(r).UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to authorize CLI")
		return
	}
	httputil.RespondOK(w, resp)
}

func (h *Handler) CLIToken(w http.ResponseWriter, r *http.Request) {
	var req CLITokenRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.ExchangeCLICode(r.Context(), req, httputil.ClientIP(r))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to exchange authorization code")
		return
	}
	httputil.RespondOK(w, resp)
}
