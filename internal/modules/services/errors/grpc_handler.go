package errors

import (
	"context"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	errorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/errors/v1"
	tracesv1 "github.com/optikklabs/proto/gen/go/optikk/query/traces/v1"
	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/services/errors/explorer"
	"github.com/optikklabs/query/internal/modules/services/errors/groups"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	errorsv1.UnimplementedErrorsServiceServer
	svcs services
}

func newGRPCHandler(svcs services) *grpcHandler { return &grpcHandler{svcs: svcs} }

func (g *grpcHandler) QueryErrorGroups(ctx context.Context, req *errorsv1.QueryErrorGroupsRequest) (*errorsv1.QueryErrorGroupsResponse, error) {
	r, err := grpcutil.BindSpanRange(ctx, req.Filters)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.explorer.QueryErrorGroups(ctx, explorer.GroupsRequest{
		RangeRequest: r,
		Limit:        int(req.Limit),
		Cursor:       req.Cursor,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error groups")
	}
	return toProtoErrorGroups(resp), nil
}

func (g *grpcHandler) GetErrorFacets(ctx context.Context, req *tracesv1.TraceFilters) (*errorsv1.ErrorFacetsResponse, error) {
	r, err := grpcutil.BindSpanRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.explorer.QueryErrorFacets(ctx, explorer.FacetsRequest{RangeRequest: r})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error facets")
	}
	return &errorsv1.ErrorFacetsResponse{
		Service:       toProtoErrorBuckets(resp.Service),
		Operation:     toProtoErrorBuckets(resp.Operation),
		HttpStatus:    toProtoErrorBuckets(resp.HTTPStatus),
		ExceptionType: toProtoErrorBuckets(resp.ExceptionType),
	}, nil
}

func (g *grpcHandler) GetErrorOverview(ctx context.Context, req *tracesv1.TraceFilters) (*errorsv1.ErrorOverviewResponse, error) {
	r, err := grpcutil.BindSpanRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.explorer.QueryErrorOverview(ctx, explorer.OverviewRequest{RangeRequest: r})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error overview")
	}
	return toProtoErrorOverview(resp), nil
}

func (g *grpcHandler) GetErrorHotspot(ctx context.Context, req *commonv1.TimeRange) (*errorsv1.ErrorHotspotResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.groups.GetErrorHotspot(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error hotspot")
	}
	return toProtoErrorHotspot(rows), nil
}

func (g *grpcHandler) GetServiceErrorRate(ctx context.Context, req *errorsv1.ServiceErrorRateRequest) (*errorsv1.ServiceErrorRateResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.groups.GetServiceErrorRate(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Service)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query service error rate")
	}
	return toProtoServiceErrorRate(rows), nil
}

func (g *grpcHandler) GetErrorGroup(ctx context.Context, req *errorsv1.ErrorGroupRequest) (*errorsv1.ErrorGroupDetail, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	d, err := g.svcs.groups.GetErrorGroupDetail(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.GroupId)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error group detail")
	}
	return &errorsv1.ErrorGroupDetail{
		GroupId:           d.GroupID,
		Service:           d.ServiceName,
		Operation:         d.OperationName,
		HttpStatus:        grpcutil.Uint16PtrToUint32(d.HTTPStatus),
		ErrorCount:        d.ErrorCount,
		LastOccurrenceMs:  d.LastOccurrenceMs,
		FirstOccurrenceMs: d.FirstOccurrenceMs,
		ExceptionType:     d.ExceptionType,
	}, nil
}

func (g *grpcHandler) GetErrorGroupFacets(ctx context.Context, req *errorsv1.ErrorGroupRequest) (*errorsv1.ErrorGroupFacetsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.groups.GetErrorGroupFacets(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.GroupId)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error group facets")
	}
	return toProtoErrorGroupFacets(rows), nil
}

func (g *grpcHandler) GetErrorGroupLatestOccurrence(ctx context.Context, req *errorsv1.ErrorGroupRequest) (*errorsv1.ErrorLatestOccurrence, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	o, err := g.svcs.groups.GetErrorGroupLatestOccurrence(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.GroupId)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error group latest occurrence")
	}
	return &errorsv1.ErrorLatestOccurrence{
		TraceId:        o.TraceID,
		SpanId:         o.SpanID,
		TimestampMs:    o.TimestampMs,
		DurationMs:     o.DurationMs,
		StatusMessage:  o.StatusMessage,
		Stacktrace:     o.Stacktrace,
		HttpMethod:     o.HTTPMethod,
		HttpRoute:      o.HTTPRoute,
		HttpStatus:     grpcutil.Uint16PtrToUint32(o.HTTPStatus),
		ServiceVersion: o.ServiceVersion,
		Environment:    o.Environment,
		Pod:            o.Pod,
		Host:           o.Host,
	}, nil
}

func (g *grpcHandler) GetErrorGroupTimeseries(ctx context.Context, req *errorsv1.ErrorGroupRequest) (*errorsv1.ErrorTimeseriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.svcs.groups.GetErrorGroupTimeseries(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.GroupId)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error group timeseries")
	}
	return toProtoErrorGroupTimeseries(rows), nil
}

func (g *grpcHandler) GetErrorGroupTraces(ctx context.Context, req *errorsv1.ErrorGroupTracesRequest) (*errorsv1.ErrorGroupTracesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), defaultTracesLimit, maxTracesLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	cur, err := cursor.Decode[groups.ErrorTracesCursor](req.Cursor)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid cursor")
	}
	resp, err := g.svcs.groups.GetErrorGroupTraces(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.GroupId, limit, cur)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query error group traces")
	}
	return toProtoErrorGroupTraces(resp), nil
}
