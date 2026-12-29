package endpoints

import "github.com/optikklabs/query/internal/shared/contracts"

type REDMetrics struct {
	RPS        float64  `json:"rps"`
	ErrorRate  *float64 `json:"errorRate"`
	ErrorCount int64    `json:"errorCount"`
	TotalCount int64    `json:"totalCount"`
	P50Ms      *float64 `json:"p50Ms"`
	P95Ms      *float64 `json:"p95Ms"`
	P99Ms      *float64 `json:"p99Ms"`
}

type TopEndpoint struct {
	OperationName string `json:"operation"`
	ServiceName   string `json:"service"`
	SpanKind      string `json:"spanKind"`
	HTTPRoute     string `json:"httpRoute"`
	HTTPMethod    string `json:"httpMethod"`
	RPCSystem     string `json:"rpcSystem"`
	REDMetrics
}

type TopDBQuery struct {
	OperationName string `json:"operation"`
	ServiceName   string `json:"service"`
	DBSystem      string `json:"dbSystem"`
	REDMetrics
}

type OperationBaseline struct {
	ServiceName   string   `json:"service"`
	OperationName string   `json:"operation"`
	P50Ms         *float64 `json:"p50Ms"`
	P95Ms         *float64 `json:"p95Ms"`
	P99Ms         *float64 `json:"p99Ms"`
	SpanCount     int64    `json:"spanCount"`
}

type TopEndpointsCursor struct {
	TotalCount    uint64 `json:"cnt"`
	ServiceName   string `json:"svc"`
	OperationName string `json:"op"`
	SpanKind      string `json:"kind,omitempty"`
	HTTPRoute     string `json:"route,omitempty"`
	HTTPMethod    string `json:"method,omitempty"`
	RPCSystem     string `json:"rpc,omitempty"`
	DBSystem      string `json:"db,omitempty"`
}

type PaginatedEndpoints struct {
	Results  []TopEndpoint      `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type PaginatedDBQueries struct {
	Results  []TopDBQuery       `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type OperationBaselineRow struct {
	SpanCount uint64    `ch:"request_total"`
	QS        []float64 `ch:"qs"`
	P50Ms     float64   `ch:"p50_ms"`
	P95Ms     float64   `ch:"p95_ms"`
	P99Ms     float64   `ch:"p99_ms"`
}

type TopDBQueryRow struct {
	ServiceName   string    `ch:"service_any"`
	OperationName string    `ch:"operation_name"`
	DBSystem      string    `ch:"db_system_any"`
	TotalCount    uint64    `ch:"request_total"`
	ErrorCount    uint64    `ch:"error_total"`
	QS            []float64 `ch:"qs"`
	P50Ms         float64   `ch:"p50_ms"`
	P95Ms         float64   `ch:"p95_ms"`
	P99Ms         float64   `ch:"p99_ms"`
}

type TopEndpointRow struct {
	ServiceName   string    `ch:"service_any"`
	OperationName string    `ch:"operation_name"`
	SpanKind      string    `ch:"kind_string_any"`
	HTTPRoute     string    `ch:"http_route_any"`
	HTTPMethod    string    `ch:"http_method_any"`
	RPCSystem     string    `ch:"rpc_system_any"`
	TotalCount    uint64    `ch:"request_total"`
	ErrorCount    uint64    `ch:"error_total"`
	QS            []float64 `ch:"qs"`
	P50Ms         float64   `ch:"p50_ms"`
	P95Ms         float64   `ch:"p95_ms"`
	P99Ms         float64   `ch:"p99_ms"`
}
