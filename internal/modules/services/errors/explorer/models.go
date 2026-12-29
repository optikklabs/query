package explorer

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

type Facets struct {
	Service       []FacetBucket `json:"service"`
	Operation     []FacetBucket `json:"operation"`
	HTTPStatus    []FacetBucket `json:"httpStatus"`
	ExceptionType []FacetBucket `json:"exceptionType"`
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
