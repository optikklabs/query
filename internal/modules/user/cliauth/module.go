package cliauth

import "github.com/go-chi/chi/v5"

func NewModule(service *Service) *Module {
	return &Module{handler: NewHandler(service)}
}

type Module struct {
	handler *Handler
}

func (m *Module) Name() string { return "user-cli-auth" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/auth/cli/authorize", m.handler.Authorize)
	group.Post("/auth/cli/token", m.handler.Token)
}
