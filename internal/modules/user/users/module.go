package users

import (
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"

	usersv1 "github.com/optikklabs/proto/gen/go/optikk/query/users/v1"
	"github.com/optikklabs/query/internal/infra/middleware"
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

func (m *Module) Name() string { return "user.users" }

func (m *Module) RegisterRoutes(group chi.Router) {
	group.Group(func(r chi.Router) {
		r.Use(middleware.RequireAdmin)
		r.Post("/users", m.handler.CreateUser)
		r.Get("/users", m.handler.ListUsers)
		r.Patch("/users/{id}/role", m.handler.UpdateUserRole)
		r.Delete("/users/{id}", m.handler.RemoveUser)
	})
}

func (m *Module) RegisterGRPC(srv grpc.ServiceRegistrar) {
	usersv1.RegisterUsersServiceServer(srv, newGRPCHandler(m.svc))
}
