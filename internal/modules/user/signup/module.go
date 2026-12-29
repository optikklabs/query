package signup

import (
	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/infra/token"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(svc *Service, tokens *token.Service) *Module {
	return &Module{
		svc:     svc,
		handler: NewHandler(svc, tokens),
	}
}

func (m *Module) Name() string { return "user.signup" }

func (m *Module) Service() *Service { return m.svc }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/auth/signup", m.handler.Signup)
	group.Post("/auth/verify-email", m.handler.VerifyEmail)
}
