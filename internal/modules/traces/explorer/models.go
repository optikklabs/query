package explorer

import (
	"time"

	"github.com/optikklabs/query/internal/shared/filterutil"
)

type Trace struct {
	Incomplete     bool     `json:"incomplete,omitempty"`
	TraceID        string   `json:"traceId"`
	StartMs        int64    `json:"startMs"`
	EndMs          int64    `json:"endMs"`
	DurationMs     float64  `json:"durationMs"`
	RootService    string   `json:"rootService"`
	RootOperation  string   `json:"rootOperation"`
	RootStatus     string   `json:"rootStatus,omitempty"`
	RootHTTPMethod string   `json:"rootHttpMethod,omitempty"`
	RootHTTPStatus string   `json:"rootHttpStatus,omitempty"`
	RootEndpoint   string   `json:"rootEndpoint,omitempty"`
	Environment    string   `json:"environment,omitempty"`
	SpanCount      uint32   `json:"spanCount"`
	HasError       bool     `json:"hasError"`
	ErrorCount     uint32   `json:"errorCount"`
	ServiceSet     []string `json:"serviceSet"`
}

type TraceCursor struct {
	Timestamp time.Time `json:"ts"`
	TraceID   string    `json:"t"`
	SpanID    string    `json:"p"`
}

type FacetBucket struct {
	Value string `json:"value"`
	Count uint64 `json:"count"`
}

type Facets struct {
	Service    []FacetBucket `json:"service"`
	Operation  []FacetBucket `json:"operation"`
	HTTPMethod []FacetBucket `json:"httpMethod"`
	HTTPStatus []FacetBucket `json:"httpStatus"`
	Status     []FacetBucket `json:"status"`
}

type TrendBucket struct {
	TimeBucketMs int64  `json:"timeBucketMs"`
	Total        uint64 `json:"total"`
	Errors       uint64 `json:"errors"`
}

type Suggestion = filterutil.Suggestion
