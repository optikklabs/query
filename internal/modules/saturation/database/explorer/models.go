package explorer

type DatastoreSystemRow struct {
	System            string   `json:"system"`
	Category          string   `json:"category"`
	QueryCount        int64    `json:"queryCount"`
	AvgMs             float64  `json:"avgMs"`
	P95Ms             float64  `json:"p95Ms"`
	ErrorRate         *float64 `json:"errorRate"`
	ActiveConnections int64    `json:"activeConnections"`
	Region            string   `json:"region"`
	LastSeenMs        int64    `json:"lastSeenMs"`
}
