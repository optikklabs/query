package fleet

type FleetPod struct {
	Pod          string   `json:"pod"`
	Host         string   `json:"host"`
	Services     []string `json:"services"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	AvgMs        *float64 `json:"avgMs"`
	P95Ms        float64  `json:"p95Ms"`
	LastSeenMs   int64    `json:"lastSeenMs"`
}
