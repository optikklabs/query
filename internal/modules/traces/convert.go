package traces

import (
	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	tracesv1 "github.com/optikklabs/proto/gen/go/optikk/query/traces/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/traces/detail/spandetail"
	"github.com/optikklabs/query/internal/modules/traces/detail/tracedetail"
	"github.com/optikklabs/query/internal/modules/traces/explorer"
)

func toProtoTrace(tr explorer.Trace) *tracesv1.Trace {
	return &tracesv1.Trace{
		Incomplete:     tr.Incomplete,
		TraceId:        tr.TraceID,
		StartMs:        tr.StartMs,
		EndMs:          tr.EndMs,
		DurationMs:     tr.DurationMs,
		RootService:    tr.RootService,
		RootOperation:  tr.RootOperation,
		RootStatus:     tr.RootStatus,
		RootHttpMethod: tr.RootHTTPMethod,
		RootHttpStatus: tr.RootHTTPStatus,
		RootEndpoint:   tr.RootEndpoint,
		Environment:    tr.Environment,
		SpanCount:      tr.SpanCount,
		HasError:       tr.HasError,
		ErrorCount:     tr.ErrorCount,
		ServiceSet:     tr.ServiceSet,
	}
}

func toProtoTraceFacets(items []explorer.FacetBucket) []*commonv1.FacetBucket {
	out := make([]*commonv1.FacetBucket, len(items))
	for i, b := range items {
		out[i] = &commonv1.FacetBucket{Value: b.Value, Count: b.Count}
	}
	return out
}

func toProtoSpanAttributes(a *spandetail.SpanAttributes) *tracesv1.SpanAttributes {
	links := make([]*tracesv1.SpanLink, len(a.Links))
	for i, l := range a.Links {
		links[i] = &tracesv1.SpanLink{
			TraceId:    l.TraceID,
			SpanId:     l.SpanID,
			TraceState: l.TraceState,
			Attributes: l.Attributes,
		}
	}
	return &tracesv1.SpanAttributes{
		SpanId:                a.SpanID,
		TraceId:               a.TraceID,
		Operation:             a.OperationName,
		Service:               a.ServiceName,
		AttributesString:      a.AttributesString,
		ResourceAttributes:    a.ResourceAttrs,
		ExceptionType:         a.ExceptionType,
		ExceptionMessage:      a.ExceptionMessage,
		ExceptionStacktrace:   a.ExceptionStacktrace,
		DbSystem:              a.DBSystem,
		DbName:                a.DBName,
		DbStatement:           a.DBStatement,
		DbStatementNormalized: a.DBStatementNormalized,
		Links:                 links,
	}
}

func toProtoRelatedTraces(rows []spandetail.RelatedTrace) *tracesv1.RelatedTracesResponse {
	items := make([]*tracesv1.RelatedTrace, len(rows))
	for i, r := range rows {
		items[i] = &tracesv1.RelatedTrace{
			TraceId:    r.TraceID,
			SpanId:     r.SpanID,
			Operation:  r.OperationName,
			Service:    r.ServiceName,
			DurationMs: r.DurationMs,
			Status:     r.Status,
			StartMs:    r.StartTime.UnixMilli(),
		}
	}
	return &tracesv1.RelatedTracesResponse{Items: items}
}

func toProtoTraceDetail(d *tracedetail.TraceDetail) *tracesv1.TraceDetail {
	out := &tracesv1.TraceDetail{ServiceMap: grpcutil.TopologyToProto(d.ServiceMap)}
	if d.Summary != nil {
		out.Summary = &tracesv1.TraceSummary{
			TraceId:        d.Summary.TraceID,
			StartMs:        d.Summary.StartMs,
			EndMs:          d.Summary.EndMs,
			DurationMs:     d.Summary.DurationMs,
			RootService:    d.Summary.RootService,
			RootOperation:  d.Summary.RootOperation,
			RootStatus:     d.Summary.RootStatus,
			RootHttpMethod: d.Summary.RootHTTPMethod,
			RootHttpStatus: d.Summary.RootHTTPStatus,
			SpanCount:      d.Summary.SpanCount,
			HasError:       d.Summary.HasError,
			ErrorCount:     d.Summary.ErrorCount,
			ServiceSet:     d.Summary.ServiceSet,
			Truncated:      d.Summary.Truncated,
			RootMissing:    d.Summary.RootMissing,
		}
	}
	out.Spans = make([]*tracesv1.SpanListItem, len(d.Spans))
	for i, sp := range d.Spans {
		out.Spans[i] = &tracesv1.SpanListItem{
			StartOffsetMs: sp.StartOffsetMs,
			SpanId:        sp.SpanID,
			ParentSpanId:  sp.ParentSpanID,
			TraceId:       sp.TraceID,
			Service:       sp.ServiceName,
			Operation:     sp.OperationName,
			SpanKind:      sp.KindString,
			Status:        sp.StatusCode,
			StatusMessage: sp.StatusMessage,
			HttpMethod:    sp.HTTPMethod,
			HttpStatus:    grpcutil.Uint16PtrToUint32(sp.HTTPStatus),
			HasError:      sp.HasError,
			DurationMs:    sp.DurationMs,
			StartMs:       sp.StartMs,
		}
	}
	out.CriticalPath = make([]*tracesv1.CriticalPathSpan, len(d.CriticalPath))
	for i, cp := range d.CriticalPath {
		out.CriticalPath[i] = &tracesv1.CriticalPathSpan{
			SpanId:     cp.SpanID,
			Operation:  cp.OperationName,
			Service:    cp.ServiceName,
			DurationMs: cp.DurationMs,
			SelfMs:     cp.SelfMs,
		}
	}
	out.ErrorPath = make([]*tracesv1.ErrorPathSpan, len(d.ErrorPath))
	for i, ep := range d.ErrorPath {
		out.ErrorPath[i] = &tracesv1.ErrorPathSpan{
			SpanId:        ep.SpanID,
			ParentSpanId:  ep.ParentSpanID,
			Operation:     ep.OperationName,
			Service:       ep.ServiceName,
			Status:        ep.Status,
			StatusMessage: ep.StatusMessage,
			StartMs:       ep.StartMs,
			DurationMs:    ep.DurationMs,
		}
	}
	out.Errors = make([]*tracesv1.TraceErrorGroup, len(d.Errors))
	for i, eg := range d.Errors {
		out.Errors[i] = toProtoTraceErrorGroup(eg)
	}
	return out
}

func toProtoTraceErrorGroup(eg tracedetail.TraceErrorGroup) *tracesv1.TraceErrorGroup {
	spans := make([]*tracesv1.TraceErrorSpan, len(eg.Spans))
	for i, sp := range eg.Spans {
		spans[i] = &tracesv1.TraceErrorSpan{
			SpanId:           sp.SpanID,
			Service:          sp.ServiceName,
			Operation:        sp.OperationName,
			ExceptionMessage: sp.ExceptionMessage,
			StatusMessage:    sp.StatusMessage,
			StartMs:          sp.StartMs,
			DurationMs:       sp.DurationMs,
		}
	}
	return &tracesv1.TraceErrorGroup{
		ExceptionType: eg.ExceptionType,
		Count:         int32(eg.Count),
		Spans:         spans,
	}
}
