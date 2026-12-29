package services

import (
	servicesv1 "github.com/optikklabs/proto/gen/go/optikk/query/services/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	redendpoints "github.com/optikklabs/query/internal/modules/services/redfleet/endpoints"
	redfleet "github.com/optikklabs/query/internal/modules/services/redfleet/fleet"
	redsummary "github.com/optikklabs/query/internal/modules/services/redfleet/summary"
)

func toProtoFleetOverview(resp redfleet.FleetOverviewResponse) *servicesv1.FleetOverviewResponse {
	items := make([]*servicesv1.ServiceREDMetric, len(resp.Services))
	for i, m := range resp.Services {
		items[i] = &servicesv1.ServiceREDMetric{
			Service:      m.ServiceName,
			RequestCount: m.RequestCount,
			ErrorCount:   m.ErrorCount,
			P50Ms:        m.P50Ms,
			P95Ms:        m.P95Ms,
			P99Ms:        m.P99Ms,
			Version:      m.Version,
			Environment:  m.Environment,
			Instances:    m.Instances,
		}
	}
	return &servicesv1.FleetOverviewResponse{Services: items}
}

func toProtoTopEndpoints(resp redendpoints.PaginatedEndpoints) *servicesv1.PaginatedEndpointsResponse {
	items := make([]*servicesv1.TopEndpoint, len(resp.Results))
	for i, e := range resp.Results {
		items[i] = &servicesv1.TopEndpoint{
			Operation:  e.OperationName,
			Service:    e.ServiceName,
			SpanKind:   e.SpanKind,
			HttpRoute:  e.HTTPRoute,
			HttpMethod: e.HTTPMethod,
			RpcSystem:  e.RPCSystem,
			Rps:        e.RPS,
			ErrorRate:  e.ErrorRate,
			ErrorCount: e.ErrorCount,
			TotalCount: e.TotalCount,
			P50Ms:      e.P50Ms,
			P95Ms:      e.P95Ms,
			P99Ms:      e.P99Ms,
		}
	}
	return &servicesv1.PaginatedEndpointsResponse{Results: items, PageInfo: grpcutil.PageInfoToProto(resp.PageInfo)}
}

func toProtoTopDBQueries(resp redendpoints.PaginatedDBQueries) *servicesv1.PaginatedDBQueriesResponse {
	items := make([]*servicesv1.TopDBQuery, len(resp.Results))
	for i, q := range resp.Results {
		items[i] = &servicesv1.TopDBQuery{
			Operation:  q.OperationName,
			Service:    q.ServiceName,
			DbSystem:   q.DBSystem,
			Rps:        q.RPS,
			ErrorRate:  q.ErrorRate,
			ErrorCount: q.ErrorCount,
			TotalCount: q.TotalCount,
			P50Ms:      q.P50Ms,
			P95Ms:      q.P95Ms,
			P99Ms:      q.P99Ms,
		}
	}
	return &servicesv1.PaginatedDBQueriesResponse{Results: items, PageInfo: grpcutil.PageInfoToProto(resp.PageInfo)}
}

func toProtoEndpointRateSeries(resp redfleet.EndpointRateSeries) *servicesv1.EndpointRateSeriesResponse {
	series := make([]*servicesv1.EndpointRateEntry, len(resp.Series))
	for i, e := range resp.Series {
		series[i] = &servicesv1.EndpointRateEntry{
			Operation:    e.OperationName,
			Rps:          e.RPS,
			RequestCount: e.RequestCount,
			ErrorRate:    grpcutil.NullableDoubles(e.ErrorRate),
			P99Ms:        grpcutil.NullableDoubles(e.P99Ms),
		}
	}
	return &servicesv1.EndpointRateSeriesResponse{
		TimestampsMs: resp.TimestampsMs,
		Series:       series,
		Totals: &servicesv1.EndpointRateTotals{
			Rps:          resp.Totals.RPS,
			RequestCount: resp.Totals.RequestCount,
			ErrorRate:    grpcutil.NullableDoubles(resp.Totals.ErrorRate),
		},
	}
}

func toProtoRequestRateSeries(resp redfleet.RequestRateSeries) *servicesv1.RequestRateSeriesResponse {
	series := make([]*servicesv1.RequestRateEntry, len(resp.Series))
	for i, e := range resp.Series {
		series[i] = &servicesv1.RequestRateEntry{Service: e.ServiceName, Rps: e.RPS}
	}
	return &servicesv1.RequestRateSeriesResponse{TimestampsMs: resp.TimestampsMs, Series: series}
}

func toProtoServicePerformance(rows []redfleet.ServicePerformancePoint) *servicesv1.ServicePerformanceResponse {
	items := make([]*servicesv1.ServicePerformancePoint, len(rows))
	for i, r := range rows {
		items[i] = &servicesv1.ServicePerformancePoint{
			TimestampMs:  r.TimestampMs,
			Rps:          r.RPS,
			RequestCount: r.RequestCount,
			ErrorCount:   r.ErrorCount,
			ErrorRate:    r.ErrorRate,
		}
	}
	return &servicesv1.ServicePerformanceResponse{Items: items}
}

func toProtoLatencyPercentiles(rows []redfleet.LatencyPercentilesPoint) *servicesv1.LatencyPercentilesResponse {
	items := make([]*servicesv1.LatencyPercentilesPoint, len(rows))
	for i, r := range rows {
		items[i] = &servicesv1.LatencyPercentilesPoint{TimestampMs: r.TimestampMs, P50Ms: r.P50Ms, P95Ms: r.P95Ms, P99Ms: r.P99Ms}
	}
	return &servicesv1.LatencyPercentilesResponse{Items: items}
}

func toProtoSaturationTimeseries(rows []redsummary.SaturationTimeSeriesPoint) *servicesv1.SaturationTimeseriesResponse {
	items := make([]*servicesv1.SaturationTimeSeriesPoint, len(rows))
	for i, r := range rows {
		items[i] = &servicesv1.SaturationTimeSeriesPoint{TimestampMs: r.TimestampMs, Value: r.Value}
	}
	return &servicesv1.SaturationTimeseriesResponse{Items: items}
}

func toProtoStatusTimeseries(rows []redfleet.StatusTimeSeriesPoint) *servicesv1.StatusTimeseriesResponse {
	items := make([]*servicesv1.StatusTimeSeriesPoint, len(rows))
	for i, r := range rows {
		items[i] = &servicesv1.StatusTimeSeriesPoint{
			TimestampMs: r.TimestampMs,
			Status_2Xx:  r.Status2xx,
			Status_4Xx:  r.Status4xx,
			Status_5Xx:  r.Status5xx,
			StatusOther: r.StatusOther,
		}
	}
	return &servicesv1.StatusTimeseriesResponse{Items: items}
}
