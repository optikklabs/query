package device

import (
	"github.com/go-chi/chi/v5"
)

type Module struct {
	svc     *Service
	handler *Handler
}

func NewModule(svc *Service) *Module {
	return &Module{
		svc:     svc,
		handler: NewHandler(svc),
	}
}

func (m *Module) Name() string { return "user.device" }

func (m *Module) Service() *Service { return m.svc }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/auth/device/code", m.handler.DeviceCode)
	group.Post("/auth/device/token", m.handler.DeviceToken)
	group.Get("/auth/device/lookup", m.handler.DeviceLookup)
	group.Post("/auth/device/approve", m.handler.DeviceApprove)
	group.Post("/auth/device/deny", m.handler.DeviceDeny)
}
