package cliauth

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	Service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{Service: service}
}

func (h *Handler) Authorize(w http.ResponseWriter, r *http.Request) {
	var req AuthorizeRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.Authorize(r.Context(), httputil.Tenant(r).UserID, req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to authorize CLI")
		return
	}
	httputil.RespondOK(w, resp)
}

func (h *Handler) Token(w http.ResponseWriter, r *http.Request) {
	var req TokenRequest
	if !httputil.BindJSON(w, r, &req) {
		return
	}
	resp, err := h.Service.ExchangeCode(r.Context(), req, httputil.ClientIP(r))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to exchange authorization code")
		return
	}
	httputil.RespondOK(w, resp)
}
