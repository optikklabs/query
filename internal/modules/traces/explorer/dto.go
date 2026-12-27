package explorer

import (
	"time"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/spanfilter"
)

type QueryRequest struct {
	spanfilter.RangeRequest

	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

type QueryResponse struct {
	Results  []Trace            `json:"results"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type traceIndexRowDTO struct {
	RootError      bool      `ch:"root_error"`
	TraceID        string    `ch:"trace_id"`
	SpanID         string    `ch:"span_id"`
	StartTime      time.Time `ch:"start_time"`
	DurationNs     uint64    `ch:"duration_ns"`
	RootService    string    `ch:"root_service"`
	RootOperation  string    `ch:"root_operation"`
	RootStatus     string    `ch:"root_status"`
	RootHTTPMethod string    `ch:"root_http_method"`
	RootHTTPStatus string    `ch:"root_http_status"`
	RootEndpoint   string    `ch:"root_endpoint"`
	Environment    string    `ch:"environment"`
}

type traceAggRow struct {
	TraceID    string    `ch:"trace_id"`
	SpanCount  uint64    `ch:"span_count"`
	ErrorCount uint64    `ch:"error_count"`
	StartTime  time.Time `ch:"start_time"`
	EndTime    time.Time `ch:"end_time"`
	ServiceSet []string  `ch:"service_set"`
}

type FacetsRequest struct {
	spanfilter.RangeRequest
}

type facetDimRow struct {
	Dim   string `ch:"dim"`
	Value string `ch:"value"`
	Count uint64 `ch:"cnt"`
}

type trendRow struct {
	TimeBucket time.Time `ch:"time_bucket"`
	Total      uint64    `ch:"total"`
	Errors     uint64    `ch:"errors"`
}

type TrendRequest struct {
	spanfilter.RangeRequest
}

type SuggestRequest = filterutil.SuggestRequest

type suggestionRow = filterutil.SuggestionRow
