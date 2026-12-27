package topology

const (
	HealthHealthy   = "healthy"
	HealthDegraded  = "degraded"
	HealthUnhealthy = "unhealthy"
)

type ServiceNode struct {
	Name         string   `json:"name"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	P50Ms        float64  `json:"p50Ms"`
	P95Ms        float64  `json:"p95Ms"`
	P99Ms        *float64 `json:"p99Ms"`
	Health       string   `json:"health"`
}

type ServiceEdge struct {
	Source     string   `json:"source"`
	Target     string   `json:"target"`
	CallCount  int64    `json:"callCount"`
	ErrorCount int64    `json:"errorCount"`
	ErrorRate  *float64 `json:"errorRate"`
	P50Ms      float64  `json:"p50Ms"`
	P95Ms      float64  `json:"p95Ms"`
}

type TopologyResponse struct {
	Nodes []ServiceNode `json:"nodes"`
	Edges []ServiceEdge `json:"edges"`
}
