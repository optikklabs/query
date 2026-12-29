package latency

type LatencyTimeSeries struct {
	TimeBucketMs int64    `json:"timeBucketMs"`
	GroupBy      string   `json:"groupBy"`
	P50Ms        *float64 `json:"p50Ms"`
	P95Ms        *float64 `json:"p95Ms"`
	P99Ms        *float64 `json:"p99Ms"`
}
