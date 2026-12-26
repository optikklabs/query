package providerkeys

import (
	"github.com/go-chi/chi/v5"
)

type Module struct {
	handler *Handler
}

func NewModule(svc *Service) *Module {
	return &Module{handler: NewHandler(svc)}
}

func (m *Module) Name() string { return "llm.providerkeys" }

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Get("/llm/provider-keys", m.handler.List)
	v1.Post("/llm/provider-keys", m.handler.Create)
	v1.Delete("/llm/provider-keys/{id}", m.handler.Delete)
}
