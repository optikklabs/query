package logs

import (
	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	logsv1 "github.com/optikklabs/proto/gen/go/optikk/query/logs/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/logs/facets"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/modules/logs/trends"
)

func logFiltersFromProto(pf *logsv1.LogFilters) shared.Filters {
	if pf == nil {
		return shared.Filters{}
	}
	return shared.Filters{
		StartMs:           pf.StartMs,
		EndMs:             pf.EndMs,
		Services:          pf.Services,
		Hosts:             pf.Hosts,
		Pods:              pf.Pods,
		Containers:        pf.Containers,
		Environments:      pf.Environments,
		Severities:        pf.Severities,
		TraceID:           pf.TraceId,
		SpanID:            pf.SpanId,
		Search:            pf.Search,
		ExcludeServices:   pf.ExcludeServices,
		ExcludeHosts:      pf.ExcludeHosts,
		ExcludeSeverities: pf.ExcludeSeverities,
		Attributes:        grpcutil.AttrFiltersFromProto(pf.Attributes),
	}
}

func toProtoLog(l shared.Log) *logsv1.Log {
	return &logsv1.Log{
		Id:                  l.ID,
		TimestampMs:         l.TimestampMs,
		ObservedTimestampMs: l.ObservedTimestampMs,
		SeverityText:        l.SeverityText,
		SeverityNumber:      uint32(l.SeverityNumber),
		SeverityBucket:      uint32(l.SeverityBucket),
		Body:                l.Body,
		TraceId:             l.TraceID,
		SpanId:              l.SpanID,
		TraceFlags:          l.TraceFlags,
		Service:             l.Service,
		Host:                l.Host,
		Pod:                 l.Pod,
		Container:           l.Container,
		Environment:         l.Environment,
		AttributesString:    l.AttributesString,
		AttributesNumber:    l.AttributesNumber,
		AttributesBool:      l.AttributesBool,
		ScopeName:           l.ScopeName,
		ScopeVersion:        l.ScopeVersion,
	}
}

func toProtoLogs(rows []shared.Log) []*logsv1.Log {
	items := make([]*logsv1.Log, len(rows))
	for i, l := range rows {
		items[i] = toProtoLog(l)
	}
	return items
}

func toProtoLogFacets(items []facets.FacetValue) []*commonv1.FacetBucket {
	out := make([]*commonv1.FacetBucket, len(items))
	for i, v := range items {
		out[i] = &commonv1.FacetBucket{Value: v.Value, Count: v.Count}
	}
	return out
}

func toProtoLogTrend(rows []trends.TrendBucket) *logsv1.LogTrendResponse {
	items := make([]*logsv1.LogTrendBucket, len(rows))
	for i, b := range rows {
		items[i] = &logsv1.LogTrendBucket{
			TimeBucketMs: b.TimeBucketMs,
			Total:        b.Total,
			Error:        b.Error,
			Warn:         b.Warn,
			Info:         b.Info,
			Debug:        b.Debug,
			Unset:        b.Unset,
		}
	}
	return &logsv1.LogTrendResponse{Items: items}
}
