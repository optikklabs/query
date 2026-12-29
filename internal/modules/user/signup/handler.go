package signup

import (
	"net/http"

	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc    *Service
	tokens *token.Service
}

func NewHandler(svc *Service, tokens *token.Service) *Handler {
	return &Handler{svc: svc, tokens: tokens}
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req SignupRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}

	response, err := h.svc.Signup(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to create account")
		return
	}
	if response.Session != nil {
		h.tokens.SetRefreshCookie(w, response.RefreshToken)
		httputil.RespondOK(w, r, SessionResponse{LoginResponse: *response.Session, APIKey: response.APIKey})
		return
	}
	httputil.RespondOK(w, r, SignupResponse{Message: response.Message})
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	response, refresh, apiKey, err := h.svc.VerifyEmail(r.Context(), req.Token)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Unable to verify email")
		return
	}
	h.tokens.SetRefreshCookie(w, refresh)
	httputil.RespondOK(w, r, SessionResponse{LoginResponse: response, APIKey: apiKey})
}
