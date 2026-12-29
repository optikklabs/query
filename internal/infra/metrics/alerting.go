package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	AlertingAuditWriteFailures = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "optikk",
		Subsystem: "alerting",
		Name:      "audit_write_failures_total",
		Help:      "Failed monitor audit writes by kind (delivery).",
	}, []string{"kind"})

	AlertingDispatchFailures = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "optikk",
		Subsystem: "alerting",
		Name:      "dispatch_failures_total",
		Help:      "Notification dispatch failures, by channel type. Unacknowledged channels remain pending for retry.",
	}, []string{"channel_type"})
)
