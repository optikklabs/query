package models

import (
	"encoding/json"
	"time"
)

type TraceSummary struct {
	TraceID        string   `json:"traceId"`
	StartMs        int64    `json:"startMs"`
	EndMs          int64    `json:"endMs"`
	DurationMs     float64  `json:"durationMs"`
	RootService    string   `json:"rootService"`
	RootOperation  string   `json:"rootOperation"`
	RootStatus     string   `json:"rootStatus,omitempty"`
	RootHTTPMethod string   `json:"rootHttpMethod,omitempty"`
	RootHTTPStatus string   `json:"rootHttpStatus,omitempty"`
	SpanCount      uint32   `json:"spanCount"`
	HasError       bool     `json:"hasError"`
	ErrorCount     uint32   `json:"errorCount"`
	ServiceSet     []string `json:"serviceSet"`
	Truncated      bool     `json:"truncated,omitempty"`

	RootMissing bool `json:"rootMissing,omitempty"`
}

type SpanEvent struct {
	SpanID      string `json:"spanId"`
	TraceID     string `json:"traceId"`
	EventName   string `json:"eventName"`
	TimestampMs int64  `json:"timestampMs"`
	Attributes  string `json:"attributes"`
}

type SpanAttributes struct {
	SpanID                string            `json:"spanId"`
	TraceID               string            `json:"traceId"`
	OperationName         string            `json:"operation"`
	ServiceName           string            `json:"service"`
	AttributesString      map[string]string `json:"attributesString"`
	ResourceAttrs         map[string]string `json:"resourceAttributes"`
	ExceptionType         string            `json:"exceptionType,omitempty"`
	ExceptionMessage      string            `json:"exceptionMessage,omitempty"`
	ExceptionStacktrace   string            `json:"exceptionStacktrace,omitempty"`
	DBSystem              string            `json:"dbSystem,omitempty"`
	DBName                string            `json:"dbName,omitempty"`
	DBStatement           string            `json:"dbStatement,omitempty"`
	DBStatementNormalized string            `json:"dbStatementNormalized,omitempty"`
	Links                 []SpanLink        `json:"links"`
}

type SpanLink struct {
	TraceID    string            `json:"traceId"`
	SpanID     string            `json:"spanId"`
	TraceState string            `json:"traceState,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type RelatedTrace struct {
	TraceID       string    `ch:"trace_id"`
	SpanID        string    `ch:"span_id"`
	OperationName string    `ch:"operation_name"`
	ServiceName   string    `ch:"service"`
	DurationMs    float64   `ch:"duration_ms"`
	Status        string    `ch:"status"`
	StartTime     time.Time `ch:"start_time"`
}

func (r RelatedTrace) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		TraceID    string  `json:"traceId"`
		SpanID     string  `json:"spanId"`
		Operation  string  `json:"operation"`
		Service    string  `json:"service"`
		DurationMs float64 `json:"durationMs"`
		Status     string  `json:"status"`
		StartMs    int64   `json:"startMs"`
	}{
		TraceID:    r.TraceID,
		SpanID:     r.SpanID,
		Operation:  r.OperationName,
		Service:    r.ServiceName,
		DurationMs: r.DurationMs,
		Status:     r.Status,
		StartMs:    r.StartTime.UnixMilli(),
	})
}

type SpanListItem struct {
	StartOffsetMs float64   `json:"startOffsetMs"`
	SpanID        string    `json:"spanId"        ch:"span_id"`
	ParentSpanID  string    `json:"parentSpanId" ch:"parent_span_id"`
	TraceID       string    `json:"traceId"       ch:"trace_id"`
	ServiceName   string    `json:"service"   ch:"service"`
	OperationName string    `json:"operation" ch:"name"`
	KindString    string    `json:"spanKind"      ch:"kind_string"`
	StatusCode    string    `json:"status"         ch:"status_code_string"`
	StatusMessage string    `json:"statusMessage"`
	HTTPMethod    string    `json:"httpMethod"`
	HTTPStatus    *uint16   `json:"httpStatus"`
	HasError      bool      `json:"hasError"      ch:"has_error"`
	DurationMs    float64   `json:"durationMs"    ch:"duration_ms"`
	Timestamp     time.Time `json:"-"              ch:"timestamp"`
	StartMs       int64     `json:"startMs"       ch:"-"`
}

type CriticalPathSpan struct {
	SpanID        string  `json:"spanId"        ch:"span_id"`
	OperationName string  `json:"operation" ch:"operation_name"`
	ServiceName   string  `json:"service"   ch:"service"`
	DurationMs    float64 `json:"durationMs"    ch:"duration_ms"`
	SelfMs        float64 `json:"selfMs"`
}

type ErrorPathSpan struct {
	SpanID        string  `json:"spanId"`
	ParentSpanID  string  `json:"parentSpanId"`
	OperationName string  `json:"operation"`
	ServiceName   string  `json:"service"`
	Status        string  `json:"status"`
	StatusMessage string  `json:"statusMessage"`
	StartMs       int64   `json:"startMs"`
	DurationMs    float64 `json:"durationMs"`
}

type TraceErrorGroup struct {
	ExceptionType string           `json:"exceptionType"`
	Count         int              `json:"count"`
	Spans         []TraceErrorSpan `json:"spans"`
}

type TraceErrorSpan struct {
	SpanID           string  `json:"spanId"`
	ServiceName      string  `json:"service"`
	OperationName    string  `json:"operation"`
	ExceptionMessage string  `json:"exceptionMessage,omitempty"`
	StatusMessage    string  `json:"statusMessage,omitempty"`
	StartMs          int64   `json:"startMs"`
	DurationMs       float64 `json:"durationMs"`
}
