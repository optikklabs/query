package app

import (
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc"
)

type Module interface {
	Name() string
	RegisterRoutes(r chi.Router)
}

type GRPCModule interface {
	RegisterGRPC(srv grpc.ServiceRegistrar)
}

type BackgroundRunner interface {
	Start()
	Stop() error
}
