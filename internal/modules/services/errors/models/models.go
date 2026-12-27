package models

import (
	"time"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/spanfilter"
)

type ErrorGroup struct {
	GroupID           string  `json:"groupId"`
	ServiceName       string  `json:"service"`
	OperationName     string  `json:"operation"`
	StatusMessage     string  `json:"statusMessage"`
	HTTPStatus        *uint16 `json:"httpStatus"`
	ErrorCount        int64   `json:"errorCount"`
	LastOccurrenceMs  int64   `json:"lastOccurrenceMs"`
	FirstOccurrenceMs int64   `json:"firstOccurrenceMs"`
	SampleTraceID     string  `json:"sampleTraceId"`
}

type ErrorGroupDetail struct {
	GroupID           string  `json:"groupId"`
	ServiceName       string  `json:"service"`
	OperationName     string  `json:"operation"`
	HTTPStatus        *uint16 `json:"httpStatus"`
	ErrorCount        int64   `json:"errorCount"`
	LastOccurrenceMs  int64   `json:"lastOccurrenceMs"`
	FirstOccurrenceMs int64   `json:"firstOccurrenceMs"`
	ExceptionType     string  `json:"exceptionType,omitempty"`
}

type ErrorGroupTrace struct {
	TraceID     string  `json:"traceId"`
	SpanID      string  `json:"spanId"`
	TimestampMs int64   `json:"timestampMs"`
	DurationMs  float64 `json:"durationMs"`
	Status      string  `json:"status"`
}

type PaginatedErrorTraces struct {
	Results  []ErrorGroupTrace  `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type ErrorLatestOccurrence struct {
	TraceID        string  `json:"traceId"`
	SpanID         string  `json:"spanId"`
	TimestampMs    int64   `json:"timestampMs"`
	DurationMs     float64 `json:"durationMs"`
	StatusMessage  string  `json:"statusMessage"`
	Stacktrace     string  `json:"stacktrace,omitempty"`
	HTTPMethod     string  `json:"httpMethod"`
	HTTPRoute      string  `json:"httpRoute"`
	HTTPStatus     *uint16 `json:"httpStatus"`
	ServiceVersion string  `json:"serviceVersion"`
	Environment    string  `json:"environment"`
	Pod            string  `json:"pod"`
	Host           string  `json:"host"`
}

type ErrorFacet struct {
	Name  string   `json:"name"`
	Count int64    `json:"count"`
	Pct   *float64 `json:"pct"`
}

type ErrorFacetGroup struct {
	Key    string       `json:"key"`
	Facets []ErrorFacet `json:"facets"`
}

type ErrorCountPoint struct {
	TimestampMs int64 `json:"timestampMs"`
	ErrorCount  int64 `json:"errorCount"`
}
type TimeSeriesPoint struct {
	ServiceName  string   `json:"service"`
	TimestampMs  int64    `json:"timestampMs"`
	RequestCount int64    `json:"requestCount"`
	ErrorCount   int64    `json:"errorCount"`
	ErrorRate    *float64 `json:"errorRate"`
	AvgMs        *float64 `json:"avgMs"`
}

type ErrorHotspotCell struct {
	ServiceName   string `json:"service"       ch:"service"`
	OperationName string `json:"operation"     ch:"operation_name"`
	GroupID       string `json:"groupId"       ch:"error_group_id"`
	ErrorCount    int64  `json:"errorCount"    ch:"error_count"`
}

type GroupsRequest struct {
	spanfilter.RangeRequest

	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

type GroupsResponse struct {
	Results  []ErrorGroup       `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type FacetsRequest struct {
	spanfilter.RangeRequest
}

type OverviewRequest struct {
	spanfilter.RangeRequest
}

// OverviewResponse drives the KPI strip and the error-volume chart from one
// round trip; both read the same filtered span set.
type OverviewResponse struct {
	Summary Summary       `json:"summary"`
	Trend   []TrendBucket `json:"trend"`
}

type Summary struct {
	TotalErrors      int64 `json:"totalErrors"`
	ActiveIssues     int64 `json:"activeIssues"`
	NewIssues        int64 `json:"newIssues"`
	ServicesAffected int64 `json:"servicesAffected"`
}

type TrendBucket struct {
	TimeBucketMs int64 `json:"timeBucketMs"`
	Errors       int64 `json:"errors"`
}

type FacetBucket struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// Facets keys mirror the DSL field names the search bar emits, so a facet
// click and a typed filter produce the same query.
type Facets struct {
	Service       []FacetBucket `json:"service"`
	Operation     []FacetBucket `json:"operation"`
	HTTPStatus    []FacetBucket `json:"httpStatus"`
	ExceptionType []FacetBucket `json:"exceptionType"`
}

type RawServiceRateRow struct {
	Service       string    `ch:"service_name"`
	BucketAt      time.Time `ch:"bucket_at"`
	RequestCount  uint64    `ch:"request_total"`
	ErrorCount    uint64    `ch:"error_total"`
	DurationMsSum float64   `ch:"duration_ms_total"`
}

type RawErrorGroupRow struct {
	GroupID         string    `ch:"error_group_id"`
	ServiceName     string    `ch:"service"`
	OperationName   string    `ch:"operation_name"`
	HTTPStatusCode  *uint16   `ch:"http_status_code"`
	ErrorCount      uint64    `ch:"error_count"`
	LastOccurrence  time.Time `ch:"last_occurrence"`
	FirstOccurrence time.Time `ch:"first_occurrence"`
	StatusMessage   string    `ch:"error_message"`
	SampleTraceID   string    `ch:"sample_trace_id"`
}

type RawErrorGroupDetailRow struct {
	GroupID         string    `ch:"error_group_id"`
	ServiceName     string    `ch:"service"`
	OperationName   string    `ch:"operation_name"`
	HTTPStatusCode  *uint16   `ch:"http_status_code"`
	ErrorCount      uint64    `ch:"error_count"`
	LastOccurrence  time.Time `ch:"last_occurrence"`
	FirstOccurrence time.Time `ch:"first_occurrence"`
	ExceptionType   string    `ch:"exception_type"`
}

type RawErrorGroupTraceRow struct {
	TraceID    string    `ch:"trace_id"`
	SpanID     string    `ch:"span_id"`
	Timestamp  time.Time `ch:"timestamp"`
	DurationMs float64   `ch:"duration_ms"`
	StatusCode string    `ch:"status_code"`
}

type RawErrorLatestOccurrenceRow struct {
	TraceID          string    `ch:"trace_id"`
	SpanID           string    `ch:"span_id"`
	Timestamp        time.Time `ch:"timestamp"`
	DurationMs       float64   `ch:"duration_ms"`
	ExceptionMessage string    `ch:"exception_message"`
	StackTrace       string    `ch:"exception_stacktrace"`
	HTTPMethod       string    `ch:"http_method"`
	HTTPRoute        string    `ch:"http_route"`
	HTTPStatusCode   *uint16   `ch:"http_status_code"`
	ServiceVersion   string    `ch:"service_version"`
	Environment      string    `ch:"environment"`
	Pod              string    `ch:"pod"`
	Host             string    `ch:"host"`
}

type RawTimeBucketCountRow struct {
	BucketAt time.Time `ch:"bucket_at"`
	Count    uint64    `ch:"count"`
}

type RawErrorHotspotRow struct {
	ServiceName   string `ch:"service"`
	OperationName string `ch:"operation_name"`
	GroupID       string `ch:"error_group_id"`
	ErrorCount    uint64 `ch:"error_count"`
}

type RawFacetDimRow struct {
	Total uint64 `ch:"total"`
	Dim   string `ch:"dim"`
	Value string `ch:"value"`
	Count uint64 `ch:"cnt"`
}

type RawSummaryRow struct {
	TotalErrors      uint64 `ch:"total_errors"`
	ActiveIssues     uint64 `ch:"active_issues"`
	NewIssues        uint64 `ch:"new_issues"`
	ServicesAffected uint64 `ch:"services_affected"`
}

type RawTrendRow struct {
	TimeBucket time.Time `ch:"time_bucket"`
	Errors     uint64    `ch:"errors"`
}

type ErrorGroupsCursor struct {
	ErrorCount uint64 `json:"cnt"`
	GroupID    string `json:"id"`
}

type ErrorTracesCursor struct {
	Timestamp time.Time `json:"ts"`
	SpanID    string    `json:"sid"`
}
