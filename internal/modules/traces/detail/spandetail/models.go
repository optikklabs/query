package spandetail

import (
	"encoding/json"
	"time"
)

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
