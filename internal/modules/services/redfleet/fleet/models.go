package fleet

import "time"

type FleetTotals struct {
	ServiceCount   int64    `json:"serviceCount"`
	TotalSpanCount int64    `json:"totalSpanCount"`
	TotalErrors    int64    `json:"totalErrors"`
	TotalRPS       float64  `json:"totalRps"`
	AvgErrorRate   *float64 `json:"avgErrorRate"`
	AvgP50Ms       *float64 `json:"avgP50Ms"`
	AvgP95Ms       *float64 `json:"avgP95Ms"`
	AvgP99Ms       *float64 `json:"avgP99Ms"`
}

type FleetOverviewResponse struct {
	Totals   FleetTotals        `json:"totals"`
	Services []ServiceREDMetric `json:"services"`
}

type ServiceREDMetric struct {
	ServiceName  string   `json:"service"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	P50Ms        *float64 `json:"p50Ms"`
	P95Ms        *float64 `json:"p95Ms"`
	P99Ms        *float64 `json:"p99Ms"`
	Version      string   `json:"version"`
	Environment  string   `json:"environment"`
	Instances    uint64   `json:"instances"`
}

type ServicePerformancePoint struct {
	TimestampMs  int64    `json:"timestampMs"`
	RPS          float64  `json:"rps"`
	RequestCount uint64   `json:"requestCount"`
	ErrorCount   uint64   `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
}

type StatusTimeSeriesPoint struct {
	TimestampMs int64   `json:"timestampMs"`
	Status2xx   float64 `json:"status2xx"`
	Status4xx   float64 `json:"status4xx"`
	Status5xx   float64 `json:"status5xx"`
	StatusOther float64 `json:"statusOther"`
}

type LatencyPercentilesPoint struct {
	TimestampMs int64    `json:"timestampMs"`
	P50Ms       *float64 `json:"p50Ms"`
	P95Ms       *float64 `json:"p95Ms"`
	P99Ms       *float64 `json:"p99Ms"`
}

type EndpointRateSeries struct {
	TimestampsMs []int64             `json:"timestampsMs"`
	Series       []EndpointRateEntry `json:"series"`
	Totals       EndpointRateTotals  `json:"totals"`
}

type EndpointRateTotals struct {
	RPS          []float64  `json:"rps"`
	RequestCount []uint64   `json:"requestCount"`
	ErrorRate    []*float64 `json:"errorRate"`
}

type EndpointRateEntry struct {
	OperationName string     `json:"operation"`
	RPS           []float64  `json:"rps"`
	RequestCount  []uint64   `json:"requestCount"`
	ErrorRate     []*float64 `json:"errorRate"`
	P99Ms         []*float64 `json:"p99Ms"`
}

type RequestRateSeries struct {
	TimestampsMs []int64            `json:"timestampsMs"`
	Series       []RequestRateEntry `json:"series"`
}

type RequestRateEntry struct {
	ServiceName string    `json:"service"`
	RPS         []float64 `json:"rps"`
}

type REDMetricsRow struct {
	Service     string    `ch:"service_name"`
	IsTotal     uint64    `ch:"is_total"`
	TotalCount  uint64    `ch:"request_total"`
	ErrorCount  uint64    `ch:"error_total"`
	QS          []float64 `ch:"qs"`
	P50Ms       float64   `ch:"p50_ms"`
	P95Ms       float64   `ch:"p95_ms"`
	P99Ms       float64   `ch:"p99_ms"`
	Version     string    `ch:"latest_version"`
	Environment string    `ch:"latest_environment"`
	Instances   uint64    `ch:"instances"`
}

type RequestRateRawRow struct {
	BucketAt     time.Time `ch:"bucket_at"`
	RequestCount uint64    `ch:"request_total"`
	ErrorCount   uint64    `ch:"error_total"`
}

type StatusBucketRow struct {
	BucketAt    time.Time `ch:"bucket_at"`
	Status2xx   uint64    `ch:"s2xx"`
	Status4xx   uint64    `ch:"s4xx"`
	Status5xx   uint64    `ch:"s5xx"`
	StatusOther uint64    `ch:"s_other"`
}

type LatencyPercentilesRow struct {
	BucketAt time.Time `ch:"bucket_at"`
	QS       []float64 `ch:"qs"`
	P50Ms    float64   `ch:"p50_ms"`
	P95Ms    float64   `ch:"p95_ms"`
	P99Ms    float64   `ch:"p99_ms"`
}

type EndpointRateRow struct {
	BucketAt      time.Time `ch:"bucket_at"`
	OperationName string    `ch:"operation_name"`
	RequestCount  uint64    `ch:"request_total"`
	ErrorCount    uint64    `ch:"error_total"`
	QS            []float64 `ch:"qs"`
}

type ServiceRequestRateRow struct {
	BucketAt     time.Time `ch:"bucket_at"`
	Service      string    `ch:"service_name"`
	RequestCount uint64    `ch:"request_total"`
}
