package auth

import (
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/infra/token"
)

func NewModule(service *Service, tokens *token.Service) *Module {
	return &Module{handler: NewHandler(service, tokens)}
}

type Module struct {
	handler *Handler
}

func (m *Module) Name() string { return "user.auth" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/auth/login", m.handler.Login)
	group.Post("/auth/refresh", m.handler.Refresh)
	group.Post("/auth/logout", m.handler.Logout)
	group.Post("/auth/forgot-password", m.handler.ForgotPassword)
	group.Post("/auth/reset-password", m.handler.ResetPassword)
	group.Post("/auth/change-password", m.handler.ChangePassword)
	group.Post("/auth/cli/authorize", m.handler.CLIAuthorize)
	group.Post("/auth/cli/token", m.handler.CLIToken)
	group.Post("/auth/cli/refresh", m.handler.CLIRefresh)
	group.Post("/auth/cli/revoke", m.handler.CLIRevoke)
	group.Get("/auth/cli/sessions", m.handler.ListCLISessions)
	group.Delete("/auth/cli/sessions/{familyId}", m.handler.RevokeCLISession)
}
