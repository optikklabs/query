package logs

import (
	"context"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	logsv1 "github.com/optikklabs/proto/gen/go/optikk/query/logs/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/modules/logs/explorer"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	logsv1.UnimplementedLogsServiceServer
	svcs services
}

func newGRPCHandler(svcs services) *grpcHandler { return &grpcHandler{svcs: svcs} }

func (g *grpcHandler) QueryLogs(ctx context.Context, req *logsv1.QueryLogsRequest) (*logsv1.QueryLogsResponse, error) {
	r, err := bindLogRange(ctx, req.Filters)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.explorer.Query(ctx, explorer.QueryRequest{
		RangeRequest: r,
		Limit:        int(req.Limit),
		Cursor:       req.Cursor,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query logs")
	}
	return &logsv1.QueryLogsResponse{
		Results:  toProtoLogs(resp.Results),
		PageInfo: grpcutil.PageInfoToProto(resp.PageInfo),
	}, nil
}

func (g *grpcHandler) GetLogFacets(ctx context.Context, req *logsv1.LogFilters) (*logsv1.LogFacets, error) {
	r, err := bindLogRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.facets.Facets(ctx, r.Filters)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query logs facets")
	}
	return &logsv1.LogFacets{
		Severity:    resp.Severity,
		Service:     toProtoLogFacets(resp.Service),
		Host:        toProtoLogFacets(resp.Host),
		Pod:         toProtoLogFacets(resp.Pod),
		Environment: toProtoLogFacets(resp.Environment),
	}, nil
}

func (g *grpcHandler) GetLogSummary(ctx context.Context, req *logsv1.LogFilters) (*logsv1.LogSummary, error) {
	r, err := bindLogRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.trends.Summary(ctx, r.Filters)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query logs summary")
	}
	return &logsv1.LogSummary{
		Total:  resp.Total,
		Errors: resp.Errors,
		Warns:  resp.Warns,
	}, nil
}

func (g *grpcHandler) GetLogTrend(ctx context.Context, req *logsv1.LogFilters) (*logsv1.LogTrendResponse, error) {
	r, err := bindLogRange(ctx, req)
	if err != nil {
		return nil, err
	}
	resp, err := g.svcs.trends.Trend(ctx, r.Filters)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query logs trend")
	}
	return toProtoLogTrend(resp), nil
}

func (g *grpcHandler) SuggestLogs(ctx context.Context, req *commonv1.SuggestRequest) (*commonv1.SuggestionsResponse, error) {
	if !explorer.IsSuggestableScalarField(req.Field) {
		return nil, grpcerr.InvalidArgument(ctx, "unsupported suggest field")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.svcs.explorer.Suggest(ctx, grpcutil.SuggestRequestFromProto(req), types.TenantFrom(ctx).TenantID)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to fetch suggestions")
	}
	return grpcutil.SuggestionsToProto(resp.Items), nil
}

func (g *grpcHandler) GetLogsByTrace(ctx context.Context, req *logsv1.GetLogsByTraceRequest) (*logsv1.LogsListResponse, error) {
	traceID := strings.ToLower(strings.TrimSpace(req.TraceId))
	if traceID == "" {
		return nil, grpcerr.InvalidArgument(ctx, "trace id required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), defaultTraceLogsLimit, maxTraceLogsLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	rows, err := g.svcs.traceLogs.GetByTraceID(ctx, types.TenantFrom(ctx).TenantID, traceID, req.StartMs, req.EndMs, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to fetch logs by trace")
	}
	return &logsv1.LogsListResponse{Items: toProtoLogs(rows)}, nil
}

func (g *grpcHandler) GetLog(ctx context.Context, req *logsv1.GetLogRequest) (*logsv1.Log, error) {
	if strings.TrimSpace(req.Id) == "" {
		return nil, grpcerr.InvalidArgument(ctx, "log id required")
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	l, err := g.svcs.logDetail.GetByID(ctx, types.TenantFrom(ctx).TenantID, req.Id, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to fetch log")
	}
	return toProtoLog(l), nil
}

func (g *grpcHandler) TailLogs(req *logsv1.TailLogsRequest, stream grpc.ServerStreamingServer[logsv1.TailLogsEvent]) error {
	ctx := stream.Context()
	tenantID := types.TenantFrom(ctx).TenantID
	f := logFiltersFromProto(req.Filters)
	f.TenantID = tenantID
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
		resp, err := g.svcs.explorer.Query(ctx, explorer.QueryRequest{
			RangeRequest: shared.RangeRequest{Filters: f},
			Limit:        100,
		})
		if err != nil {
			return grpcerr.FromService(ctx, err, "Failed to tail logs")
		}
		maxMs := sinceMs
		sentAny := false
		for i := len(resp.Results) - 1; i >= 0; i-- {
			l := resp.Results[i]
			if _, dup := seen[l.ID]; dup {
				continue
			}
			seen[l.ID] = l.TimestampMs
			if l.TimestampMs > maxMs {
				maxMs = l.TimestampMs
			}
			if err := stream.Send(&logsv1.TailLogsEvent{Log: toProtoLog(l), Cursor: strconv.FormatInt(maxMs, 10)}); err != nil {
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
			if err := stream.Send(&logsv1.TailLogsEvent{Cursor: strconv.FormatInt(sinceMs, 10), Heartbeat: true}); err != nil {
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

func bindLogRange(ctx context.Context, pf *logsv1.LogFilters) (shared.RangeRequest, error) {
	if pf == nil {
		return shared.RangeRequest{}, grpcerr.InvalidArgument(ctx, "filters are required")
	}
	r := shared.RangeRequest{Filters: logFiltersFromProto(pf)}
	if err := r.BindTenant(types.TenantFrom(ctx).TenantID); err != nil {
		return shared.RangeRequest{}, grpcerr.FromService(ctx, err, "invalid filters")
	}
	return r, nil
}
