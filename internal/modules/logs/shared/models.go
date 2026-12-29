package shared

import "time"

const LogColumns = `log_id, timestamp, observed_timestamp, severity_text, severity_number, severity_bucket,
	body, trace_id, span_id, trace_flags,
	service, host, pod, container, environment,
	attributes_string, attributes_number, attributes_bool,
	scope_name, scope_version`

type Log struct {
	ID                  string             `json:"id"`
	TimestampMs         int64              `json:"timestampMs"`
	ObservedTimestampMs int64              `json:"observedTimestampMs"`
	SeverityText        string             `json:"severityText"`
	SeverityNumber      uint8              `json:"severityNumber"`
	SeverityBucket      uint8              `json:"severityBucket"`
	Body                string             `json:"body"`
	TraceID             string             `json:"traceId"`
	SpanID              string             `json:"spanId"`
	TraceFlags          uint32             `json:"traceFlags"`
	Service             string             `json:"service"`
	Host                string             `json:"host"`
	Pod                 string             `json:"pod"`
	Container           string             `json:"container"`
	Environment         string             `json:"environment"`
	AttributesString    map[string]string  `json:"attributesString,omitempty"`
	AttributesNumber    map[string]float64 `json:"attributesNumber,omitempty"`
	AttributesBool      map[string]bool    `json:"attributesBool,omitempty"`
	ScopeName           string             `json:"scopeName"`
	ScopeVersion        string             `json:"scopeVersion"`
}

type LogRow struct {
	LogID             string             `ch:"log_id"`
	Timestamp         time.Time          `ch:"timestamp"`
	ObservedTimestamp time.Time          `ch:"observed_timestamp"`
	SeverityText      string             `ch:"severity_text"`
	SeverityNumber    uint8              `ch:"severity_number"`
	SeverityBucket    uint8              `ch:"severity_bucket"`
	Body              string             `ch:"body"`
	TraceID           string             `ch:"trace_id"`
	SpanID            string             `ch:"span_id"`
	TraceFlags        uint32             `ch:"trace_flags"`
	Service           string             `ch:"service"`
	Host              string             `ch:"host"`
	Pod               string             `ch:"pod"`
	Container         string             `ch:"container"`
	Environment       string             `ch:"environment"`
	AttributesString  map[string]string  `ch:"attributes_string"`
	AttributesNumber  map[string]float64 `ch:"attributes_number"`
	AttributesBool    map[string]bool    `ch:"attributes_bool"`
	ScopeName         string             `ch:"scope_name"`
	ScopeVersion      string             `ch:"scope_version"`
}

func MapLog(d LogRow) Log {
	return Log{
		ID:                  d.LogID,
		TimestampMs:         d.Timestamp.UnixMilli(),
		ObservedTimestampMs: d.ObservedTimestamp.UnixMilli(),
		SeverityText:        d.SeverityText,
		SeverityNumber:      d.SeverityNumber,
		SeverityBucket:      d.SeverityBucket,
		Body:                d.Body,
		TraceID:             d.TraceID,
		SpanID:              d.SpanID,
		TraceFlags:          d.TraceFlags,
		Service:             d.Service,
		Host:                d.Host,
		Pod:                 d.Pod,
		Container:           d.Container,
		Environment:         d.Environment,
		AttributesString:    d.AttributesString,
		AttributesNumber:    d.AttributesNumber,
		AttributesBool:      d.AttributesBool,
		ScopeName:           d.ScopeName,
		ScopeVersion:        d.ScopeVersion,
	}
}

func MapLogs(rows []LogRow) []Log {
	out := make([]Log, len(rows))
	for i, r := range rows {
		out[i] = MapLog(r)
	}
	return out
}
