package containerdetail

import "github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"

// MetricValue is a fleet-wide percentage; Value is null when nothing reported
// the metric in the window.
type MetricValue struct {
	Value *float64 `json:"value"`
}

type SeriesPoint = seriesgroup.Point

type PodOverview struct {
	Pod          string   `json:"pod"`
	Host         string   `json:"host,omitempty"`
	LastSeenMs   *int64   `json:"lastSeenMs"`
	Containers   []string `json:"containers"`
	Services     []string `json:"services"`
	Environments []string `json:"environments"`
	Namespaces   []string `json:"namespaces"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	// Rates and latencies are null when the pod served no requests.
	ErrorRate        *float64 `json:"errorRate"`
	AvgMs            *float64 `json:"avgMs"`
	P95Ms            *float64 `json:"p95Ms"`
	AvailableMetrics []string `json:"availableMetrics"`
}
