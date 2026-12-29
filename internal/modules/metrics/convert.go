package metrics

import (
	metricsv1 "github.com/optikklabs/proto/gen/go/optikk/query/metrics/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/metrics/core"
)

func toProtoMetricNames(entries []core.MetricNameEntry) *metricsv1.MetricNamesResponse {
	items := make([]*metricsv1.MetricNameEntry, len(entries))
	for i, e := range entries {
		items[i] = &metricsv1.MetricNameEntry{
			Incompatible: e.Incompatible,
			Name:         e.Name,
			Type:         e.Type,
			Unit:         e.Unit,
			Description:  e.Description,
			Temporality:  e.Temporality,
			IsMonotonic:  e.IsMonotonic,
		}
	}
	return &metricsv1.MetricNamesResponse{Items: items}
}

func toProtoMetricTags(tags []core.TagEntry) *metricsv1.MetricTagsResponse {
	items := make([]*metricsv1.TagEntry, len(tags))
	for i, t := range tags {
		items[i] = &metricsv1.TagEntry{Key: t.Key, Values: t.Values}
	}
	return &metricsv1.MetricTagsResponse{Items: items}
}

func fromProtoQueryRequest(req *metricsv1.QueryMetricsRequest) core.QueryRequest {
	queries := make([]core.MetricQuery, len(req.Queries))
	for i, q := range req.Queries {
		where := make([]core.Filter, len(q.Where))
		for j, w := range q.Where {
			where[j] = core.Filter{Key: w.Key, Operator: w.Operator, Value: core.FilterValues(w.Values)}
		}
		queries[i] = core.MetricQuery{
			ID:          q.Id,
			Aggregation: q.Aggregation,
			MetricName:  q.MetricName,
			Where:       where,
			GroupBy:     q.GroupBy,
		}
	}
	return core.QueryRequest{
		StartMs: req.StartMs,
		EndMs:   req.EndMs,
		Step:    req.Step,
		Queries: queries,
	}
}

func toProtoQueryResponse(res *core.QueryResponse) *metricsv1.QueryMetricsResponse {
	out := make(map[string]*metricsv1.MetricQueryResult, len(res.Results))
	for id, r := range res.Results {
		series := make([]*metricsv1.MetricSeries, len(r.Series))
		for i, s := range r.Series {
			series[i] = &metricsv1.MetricSeries{Tags: s.Tags, Values: grpcutil.NullableDoubles(s.Values)}
		}
		out[id] = &metricsv1.MetricQueryResult{
			StartMs:      r.StartMs,
			EndMs:        r.EndMs,
			TimestampsMs: r.TimestampsMs,
			Series:       series,
		}
	}
	return &metricsv1.QueryMetricsResponse{Results: out}
}
