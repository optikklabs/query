package nodes

type InfrastructureNode struct {
	Host         string   `json:"host"`
	PodCount     int64    `json:"podCount"`
	Services     []string `json:"services"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	AvgMs        *float64 `json:"avgMs"`
	P95Ms        float64  `json:"p95Ms"`
	LastSeenMs   int64    `json:"lastSeenMs"`
}

type InfrastructureNodeService struct {
	ServiceName  string   `json:"service"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	AvgMs        *float64 `json:"avgMs"`
	P95Ms        float64  `json:"p95Ms"`
	PodCount     int64    `json:"podCount"`
}

type InfrastructureNodeSummary struct {
	HealthyNodes   int64 `json:"healthyNodes"`
	DegradedNodes  int64 `json:"degradedNodes"`
	UnhealthyNodes int64 `json:"unhealthyNodes"`
	TotalPods      int64 `json:"totalPods"`
}
