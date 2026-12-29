package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	GRPCStarted = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "optikk",
		Subsystem: "grpc",
		Name:      "started_total",
		Help:      "Total gRPC calls started, labeled by full method.",
	}, []string{"method"})

	GRPCHandled = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "optikk",
		Subsystem: "grpc",
		Name:      "handled_total",
		Help:      "Total gRPC calls completed, labeled by full method and status code.",
	}, []string{"method", "code"})

	GRPCInFlight = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "optikk",
		Subsystem: "grpc",
		Name:      "in_flight",
		Help:      "gRPC calls currently executing, labeled by full method.",
	}, []string{"method"})

	GRPCDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "optikk",
		Subsystem: "grpc",
		Name:      "duration_seconds",
		Help:      "gRPC call handling duration in seconds, labeled by full method.",
		Buckets:   httpBuckets,
	}, []string{"method"})
)
