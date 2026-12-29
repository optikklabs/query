package errors

import (
	errorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/errors/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/services/errors/explorer"
	"github.com/optikklabs/query/internal/modules/services/errors/groups"
)

func toProtoErrorGroups(resp explorer.GroupsResponse) *errorsv1.QueryErrorGroupsResponse {
	items := make([]*errorsv1.ErrorGroup, len(resp.Results))
	for i, eg := range resp.Results {
		items[i] = &errorsv1.ErrorGroup{
			GroupId:           eg.GroupID,
			Service:           eg.ServiceName,
			Operation:         eg.OperationName,
			StatusMessage:     eg.StatusMessage,
			HttpStatus:        grpcutil.Uint16PtrToUint32(eg.HTTPStatus),
			ErrorCount:        eg.ErrorCount,
			LastOccurrenceMs:  eg.LastOccurrenceMs,
			FirstOccurrenceMs: eg.FirstOccurrenceMs,
			SampleTraceId:     eg.SampleTraceID,
		}
	}
	return &errorsv1.QueryErrorGroupsResponse{
		Results:  items,
		PageInfo: grpcutil.PageInfoToProto(resp.PageInfo),
	}
}

func toProtoErrorBuckets(buckets []explorer.FacetBucket) []*errorsv1.ErrorFacetBucket {
	out := make([]*errorsv1.ErrorFacetBucket, len(buckets))
	for i, b := range buckets {
		out[i] = &errorsv1.ErrorFacetBucket{Value: b.Value, Count: b.Count}
	}
	return out
}

func toProtoErrorOverview(resp explorer.OverviewResponse) *errorsv1.ErrorOverviewResponse {
	trend := make([]*errorsv1.ErrorTrendBucket, len(resp.Trend))
	for i, b := range resp.Trend {
		trend[i] = &errorsv1.ErrorTrendBucket{TimeBucketMs: b.TimeBucketMs, Errors: b.Errors}
	}
	return &errorsv1.ErrorOverviewResponse{
		Summary: &errorsv1.ErrorOverviewSummary{
			TotalErrors:      resp.Summary.TotalErrors,
			ActiveIssues:     resp.Summary.ActiveIssues,
			NewIssues:        resp.Summary.NewIssues,
			ServicesAffected: resp.Summary.ServicesAffected,
		},
		Trend: trend,
	}
}

func toProtoErrorHotspot(rows []groups.ErrorHotspotCell) *errorsv1.ErrorHotspotResponse {
	items := make([]*errorsv1.ErrorHotspotCell, len(rows))
	for i, c := range rows {
		items[i] = &errorsv1.ErrorHotspotCell{
			Service:    c.ServiceName,
			Operation:  c.OperationName,
			GroupId:    c.GroupID,
			ErrorCount: c.ErrorCount,
		}
	}
	return &errorsv1.ErrorHotspotResponse{Items: items}
}

func toProtoServiceErrorRate(rows []groups.TimeSeriesPoint) *errorsv1.ServiceErrorRateResponse {
	items := make([]*errorsv1.ServiceErrorRatePoint, len(rows))
	for i, p := range rows {
		items[i] = &errorsv1.ServiceErrorRatePoint{
			Service:      p.ServiceName,
			TimestampMs:  p.TimestampMs,
			RequestCount: p.RequestCount,
			ErrorCount:   p.ErrorCount,
			ErrorRate:    p.ErrorRate,
			AvgMs:        p.AvgMs,
		}
	}
	return &errorsv1.ServiceErrorRateResponse{Items: items}
}

func toProtoErrorGroupFacets(rows []groups.ErrorFacetGroup) *errorsv1.ErrorGroupFacetsResponse {
	items := make([]*errorsv1.ErrorFacetGroup, len(rows))
	for i, grp := range rows {
		facets := make([]*errorsv1.ErrorFacet, len(grp.Facets))
		for j, f := range grp.Facets {
			facets[j] = &errorsv1.ErrorFacet{Name: f.Name, Count: f.Count, Pct: f.Pct}
		}
		items[i] = &errorsv1.ErrorFacetGroup{Key: grp.Key, Facets: facets}
	}
	return &errorsv1.ErrorGroupFacetsResponse{Items: items}
}

func toProtoErrorGroupTimeseries(rows []groups.ErrorCountPoint) *errorsv1.ErrorTimeseriesResponse {
	items := make([]*errorsv1.ErrorTimeSeriesPoint, len(rows))
	for i, p := range rows {
		items[i] = &errorsv1.ErrorTimeSeriesPoint{TimestampMs: p.TimestampMs, ErrorCount: p.ErrorCount}
	}
	return &errorsv1.ErrorTimeseriesResponse{Items: items}
}

func toProtoErrorGroupTraces(resp groups.PaginatedErrorTraces) *errorsv1.ErrorGroupTracesResponse {
	items := make([]*errorsv1.ErrorGroupTrace, len(resp.Results))
	for i, tr := range resp.Results {
		items[i] = &errorsv1.ErrorGroupTrace{
			TraceId:     tr.TraceID,
			SpanId:      tr.SpanID,
			TimestampMs: tr.TimestampMs,
			DurationMs:  tr.DurationMs,
			Status:      tr.Status,
		}
	}
	return &errorsv1.ErrorGroupTracesResponse{
		Results:  items,
		PageInfo: grpcutil.PageInfoToProto(resp.PageInfo),
	}
}
