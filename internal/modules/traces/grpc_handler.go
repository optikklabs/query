package traces

import (
	"context"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	tracesv1 "github.com/optikklabs/proto/gen/go/optikk/query/traces/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/traces/detail/spandetail"
	"github.com/optikklabs/query/internal/modules/traces/detail/tracedetail"
	"github.com/optikklabs/query/internal/modules/traces/explorer"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/spanfilter"
)

func RegisterGRPC(srv grpc.ServiceRegistrar, expSvc *explorer.Service, traceSvc *tracedetail.Service, spanSvc *spandetail.Service) {
	tracesv1.RegisterTracesServiceServer(srv, &grpcHandler{
		explorer: expSvc,
		traces:   traceSvc,
		spans:    spanSvc,
	})
}

type grpcHandler struct {
	tracesv1.UnimplementedTracesServiceServer
	explorer *explorer.Service
	traces   *tracedetail.Service
	spans    *spandetail.Service
}

func (g *grpcHandler) QueryTraces(ctx context.Context, req *tracesv1.QueryTracesRequest) (*tracesv1.QueryTracesResponse, error) {
	r, err := grpcutil.BindSpanRange(ctx, req.Filters)
	if err != nil {
		return nil, err
	}
	resp, err := g.explorer.Query(ctx, explorer.QueryRequest{
		RangeRequest: r,
		Limit:        int(req.Limit),
		Cursor:       req.Cursor,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query traces")
	}
	items := make([]*tracesv1.Trace, len(resp.Results))
	for i, tr := range resp.Results {
		items[i] = toProtoTrace(tr)
	}
	return &tracesv1.QueryTracesResponse{
		Results:  items,
		PageInfo: grpcutil.PageInfoToProto(resp.PageInfo),
	}, nil
}

func (g *grpcHandler) GetTraceFacets(ctx context.Context, req *tracesv1.TraceFilters) (*tracesv1.TraceFacets, error) {
	r, err := grpcutil.BindSpanRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.explorer.QueryFacets(ctx, explorer.FacetsRequest{RangeRequest: r})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query trace facets")
	}
	return &tracesv1.TraceFacets{
		Service:    toProtoTraceFacets(resp.Service),
		Operation:  toProtoTraceFacets(resp.Operation),
		HttpMethod: toProtoTraceFacets(resp.HTTPMethod),
		HttpStatus: toProtoTraceFacets(resp.HTTPStatus),
		Status:     toProtoTraceFacets(resp.Status),
	}, nil
}

func (g *grpcHandler) GetTraceTrend(ctx context.Context, req *tracesv1.TraceFilters) (*tracesv1.TraceTrendResponse, error) {
	r, err := grpcutil.BindSpanRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.explorer.QueryTrend(ctx, explorer.TrendRequest{RangeRequest: r})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query trace trend")
	}
	items := make([]*tracesv1.TraceTrendBucket, len(resp))
	for i, b := range resp {
		items[i] = &tracesv1.TraceTrendBucket{
			TimeBucketMs: b.TimeBucketMs,
			Total:        b.Total,
			Errors:       b.Errors,
		}
	}
	return &tracesv1.TraceTrendResponse{Items: items}, nil
}

func (g *grpcHandler) SuggestTraces(ctx context.Context, req *commonv1.SuggestRequest) (*commonv1.SuggestionsResponse, error) {
	if !explorer.IsScalarField(req.Field) {
		return nil, grpcerr.InvalidArgument(ctx, "unsupported suggest field")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.explorer.Suggest(ctx, grpcutil.SuggestRequestFromProto(req), contracts.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to fetch suggestions")
	}
	return grpcutil.SuggestionsToProto(resp.Items), nil
}

func (g *grpcHandler) GetTrace(ctx context.Context, req *tracesv1.GetTraceRequest) (*tracesv1.TraceDetail, error) {
	traceID := strings.ToLower(strings.TrimSpace(req.TraceId))
	if traceID == "" {
		return nil, grpcerr.InvalidArgument(ctx, "trace id required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	d, err := g.traces.GetTraceDetail(ctx, contracts.TenantFrom(ctx).TenantID, traceID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to fetch trace")
	}
	return toProtoTraceDetail(d), nil
}

func (g *grpcHandler) GetSpanEvents(ctx context.Context, req *tracesv1.GetTraceRequest) (*tracesv1.SpanEventsResponse, error) {
	traceID := strings.ToLower(strings.TrimSpace(req.TraceId))
	if traceID == "" {
		return nil, grpcerr.InvalidArgument(ctx, "trace id required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	events, err := g.spans.GetSpanEvents(ctx, contracts.TenantFrom(ctx).TenantID, traceID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query span events")
	}
	items := make([]*tracesv1.SpanEvent, len(events))
	for i, e := range events {
		items[i] = &tracesv1.SpanEvent{
			SpanId:      e.SpanID,
			TraceId:     e.TraceID,
			EventName:   e.EventName,
			TimestampMs: e.TimestampMs,
			Attributes:  e.Attributes,
		}
	}
	return &tracesv1.SpanEventsResponse{Items: items}, nil
}

func (g *grpcHandler) GetSpanAttributes(ctx context.Context, req *tracesv1.GetSpanAttributesRequest) (*tracesv1.SpanAttributes, error) {
	traceID := strings.ToLower(strings.TrimSpace(req.TraceId))
	spanID := strings.ToLower(strings.TrimSpace(req.SpanId))
	if traceID == "" || spanID == "" {
		return nil, grpcerr.InvalidArgument(ctx, "traceId and spanId are required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	a, err := g.spans.GetSpanAttributes(ctx, contracts.TenantFrom(ctx).TenantID, traceID, spanID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query span attributes")
	}
	return toProtoSpanAttributes(a), nil
}

func (g *grpcHandler) GetRelatedTraces(ctx context.Context, req *tracesv1.GetRelatedTracesRequest) (*tracesv1.RelatedTracesResponse, error) {
	traceID := strings.ToLower(strings.TrimSpace(req.TraceId))
	if traceID == "" || req.Service == "" || req.Operation == "" {
		return nil, grpcerr.InvalidArgument(ctx, "traceId, service, and operation are required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), 10, 50)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	rows, err := g.spans.GetRelatedTraces(ctx, contracts.TenantFrom(ctx).TenantID, req.Service, req.Operation, req.StartMs, req.EndMs, traceID, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query related traces")
	}
	return toProtoRelatedTraces(rows), nil
}

func (g *grpcHandler) TailTraces(req *tracesv1.TailTracesRequest, stream grpc.ServerStreamingServer[tracesv1.TailTracesEvent]) error {
	ctx := stream.Context()
	f := grpcutil.TraceFiltersFromProto(req.Filters)
	f.TenantID = contracts.TenantFrom(ctx).TenantID
	if err := filterutil.ValidateAttrs(f.Attributes); err != nil {
		return grpcerr.FromService(ctx, err, "invalid attribute filter")
	}
	sinceMs := time.Now().Add(-30 * time.Second).UnixMilli()
	if cur, err := strconv.ParseInt(strings.TrimSpace(req.ResumeCursor), 10, 64); err == nil && cur > 0 {
		sinceMs = cur
	}
	pollEvery := grpcutil.ClampPollInterval(time.Duration(req.PollIntervalMs) * time.Millisecond)
	deadline := time.Now().Add(grpcutil.StreamMaxLifetime)
	seen := make(map[string]int64)
	lastSent := time.Now()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	for {
		f.StartMs = sinceMs
		f.EndMs = time.Now().UnixMilli() + 1
		resp, err := g.explorer.Query(ctx, explorer.QueryRequest{
			RangeRequest: spanfilter.RangeRequest{Filters: f},
			Limit:        100,
		})
		if err != nil {
			return grpcerr.FromService(ctx, err, "Failed to tail traces")
		}
		maxMs := sinceMs
		sentAny := false
		for i := len(resp.Results) - 1; i >= 0; i-- {
			tr := resp.Results[i]
			if _, dup := seen[tr.TraceID]; dup {
				continue
			}
			seen[tr.TraceID] = tr.StartMs
			if tr.StartMs > maxMs {
				maxMs = tr.StartMs
			}
			if err := stream.Send(&tracesv1.TailTracesEvent{
				Trace:  toProtoTrace(tr),
				Cursor: strconv.FormatInt(maxMs, 10),
			}); err != nil {
				return err
			}
			sentAny = true
			lastSent = time.Now()
		}
		if maxMs > sinceMs {
			sinceMs = maxMs
		}
		grpcutil.PruneSeen(seen, sinceMs-grpcutil.SeenRetentionMs)
		if !sentAny && time.Since(lastSent) >= grpcutil.StreamHeartbeatInterval {
			if err := stream.Send(&tracesv1.TailTracesEvent{
				Cursor:    strconv.FormatInt(sinceMs, 10),
				Heartbeat: true,
			}); err != nil {
				return err
			}
			lastSent = time.Now()
		}
		if time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
