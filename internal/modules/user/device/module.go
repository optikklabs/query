package device

import (
	"github.com/go-chi/chi/v5"
)

func NewModule(service *Service) *Module {
	return &Module{handler: NewHandler(service)}
}

type Module struct {
	handler *Handler
}

func (m *Module) Name() string { return "user.device" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Post("/auth/device/code", m.handler.DeviceCode)
	group.Post("/auth/device/token", m.handler.DeviceToken)
	group.Get("/auth/device/lookup", m.handler.DeviceLookup)
	group.Post("/auth/device/approve", m.handler.DeviceApprove)
	group.Post("/auth/device/deny", m.handler.DeviceDeny)
}
