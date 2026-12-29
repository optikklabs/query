package deployments

import (
	deploymentsv1 "github.com/optikklabs/proto/gen/go/optikk/query/deployments/v1"
	"github.com/optikklabs/query/internal/modules/deployments/core"
)

func toProtoListDeployments(resp core.ListResponse) *deploymentsv1.ListDeploymentsResponse {
	items := make([]*deploymentsv1.Deployment, len(resp.Items))
	for i, d := range resp.Items {
		items[i] = &deploymentsv1.Deployment{
			Service:         d.Service,
			Environment:     d.Environment,
			Version:         d.Version,
			PreviousVersion: d.PreviousVersion,
			FirstSeenMs:     d.FirstSeenMs,
			TimelineEndMs:   d.TimelineEndMs,
			TrafficShare:    d.TrafficShare,
			RequestCount:    d.RequestCount,
			ErrorRate:       d.ErrorRate,
			ErrorRateDelta:  d.ErrorRateDelta,
			P95Ms:           d.P95Ms,
			P95DeltaMs:      d.P95DeltaMs,
		}
	}
	return &deploymentsv1.ListDeploymentsResponse{
		Items:        items,
		Environments: resp.Environments,
		Summary: &deploymentsv1.ListSummary{
			DeploymentCount:   int32(resp.Summary.DeploymentCount),
			ServiceCount:      int32(resp.Summary.ServiceCount),
			EnvironmentCount:  int32(resp.Summary.EnvironmentCount),
			LatestFirstSeenMs: resp.Summary.LatestFirstSeenMs,
		},
	}
}

func toProtoCompare(resp core.CompareResponse) *deploymentsv1.CompareResponse {
	return &deploymentsv1.CompareResponse{
		Context: toProtoContext(resp.Context),
		Metrics: &deploymentsv1.ComparisonMetrics{
			Requests:  toProtoMetricComparison(resp.Metrics.Requests),
			Errors:    toProtoMetricComparison(resp.Metrics.Errors),
			ErrorRate: toProtoMetricComparison(resp.Metrics.ErrorRate),
			P50Ms:     toProtoMetricComparison(resp.Metrics.P50Ms),
			P75Ms:     toProtoMetricComparison(resp.Metrics.P75Ms),
			P90Ms:     toProtoMetricComparison(resp.Metrics.P90Ms),
			P95Ms:     toProtoMetricComparison(resp.Metrics.P95Ms),
			P99Ms:     toProtoMetricComparison(resp.Metrics.P99Ms),
		},
	}
}

func toProtoTraffic(resp core.TrafficResponse) *deploymentsv1.TrafficResponse {
	series := make([]*deploymentsv1.TrafficSeries, len(resp.Series))
	for i, s := range resp.Series {
		series[i] = &deploymentsv1.TrafficSeries{Version: s.Version, Requests: s.Requests}
	}
	return &deploymentsv1.TrafficResponse{
		Context:      toProtoContext(resp.Context),
		TimestampsMs: resp.TimestampsMs,
		Series:       series,
	}
}

func toProtoErrorChanges(resp core.ErrorChangesResponse) *deploymentsv1.ErrorChangesResponse {
	return &deploymentsv1.ErrorChangesResponse{
		Context:   toProtoContext(resp.Context),
		NewErrors: toProtoErrorChangeSlice(resp.New),
		Resolved:  toProtoErrorChangeSlice(resp.Resolved),
	}
}

func toProtoErrorChangeSlice(src []core.ErrorChange) []*deploymentsv1.ErrorChange {
	out := make([]*deploymentsv1.ErrorChange, len(src))
	for i, c := range src {
		out[i] = &deploymentsv1.ErrorChange{
			GroupId:       c.GroupID,
			Operation:     c.OperationName,
			ExceptionType: c.ExceptionType,
			CurrentCount:  c.CurrentCount,
			BaselineCount: c.BaselineCount,
		}
	}
	return out
}

func toProtoContext(c core.Context) *deploymentsv1.DeploymentContext {
	return &deploymentsv1.DeploymentContext{
		Service:         c.Service,
		Environment:     c.Environment,
		Version:         c.Version,
		BaselineVersion: c.BaselineVersion,
		FirstSeenMs:     c.FirstSeenMs,
		Window: &deploymentsv1.Window{
			CurrentStartMs:  c.Window.CurrentStartMs,
			CurrentEndMs:    c.Window.CurrentEndMs,
			BaselineStartMs: c.Window.BaselineStartMs,
			BaselineEndMs:   c.Window.BaselineEndMs,
		},
	}
}

func toProtoMetricComparison(m core.MetricComparison) *deploymentsv1.MetricComparison {
	return &deploymentsv1.MetricComparison{
		Current:      m.Current,
		Baseline:     m.Baseline,
		Delta:        m.Delta,
		DeltaPercent: m.DeltaPercent,
	}
}

func toProtoRED(r core.REDValues) *deploymentsv1.REDValues {
	return &deploymentsv1.REDValues{
		Requests:  r.Requests,
		Errors:    r.Errors,
		ErrorRate: r.ErrorRate,
		P95Ms:     r.P95Ms,
	}
}

func toProtoDimensionDiff(resp core.DimensionDiffResponse) *deploymentsv1.DimensionDiffResponse {
	items := make([]*deploymentsv1.DimensionDiff, len(resp.Items))
	for i, d := range resp.Items {
		var base *deploymentsv1.REDValues
		if d.Baseline != nil {
			base = toProtoRED(*d.Baseline)
		}
		items[i] = &deploymentsv1.DimensionDiff{
			Name:           d.Name,
			Current:        toProtoRED(d.Current),
			Baseline:       base,
			RequestDelta:   d.RequestDelta,
			ErrorRateDelta: d.ErrorRateDelta,
			P95DeltaMs:     d.P95DeltaMs,
		}
	}
	return &deploymentsv1.DimensionDiffResponse{Context: toProtoContext(resp.Context), Items: items}
}
