package models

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
