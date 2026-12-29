package summary

import "time"

type ServiceSummaryResponse struct {
	ServiceName       string   `json:"service"`
	RequestCount      int64    `json:"requestCount"`
	ErrorCount        int64    `json:"errorCount"`
	RPS               float64  `json:"rps"`
	ErrorRate         *float64 `json:"errorRate"`
	P50Ms             *float64 `json:"p50Ms"`
	P95Ms             *float64 `json:"p95Ms"`
	P99Ms             *float64 `json:"p99Ms"`
	CPUUtilization    *float64 `json:"cpuUtilization"`
	MemoryUtilization *float64 `json:"memoryUtilization"`
	DiskUtilization   *float64 `json:"diskUtilization"`
}

type SaturationTimeSeriesPoint struct {
	TimestampMs int64    `json:"timestampMs"`
	Value       *float64 `json:"value"`
}

type ServiceMetricRow struct {
	Service    string   `ch:"service"`
	MetricName string   `ch:"metric_name"`
	TotalRows  uint64   `ch:"total_rows"`
	ValidCount uint64   `ch:"valid_count"`
	Value      *float64 `ch:"value"`
}

type SaturationPointRow struct {
	BucketAt   time.Time `ch:"bucket_at"`
	MetricName string    `ch:"metric_name"`
	TotalRows  uint64    `ch:"total_rows"`
	ValidCount uint64    `ch:"valid_count"`
	Value      *float64  `ch:"value"`
}
