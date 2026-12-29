package monitors

import (
	"context"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	monitorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/monitors/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

type grpcHandler struct {
	monitorsv1.UnimplementedMonitorsServiceServer
	svc     *Service
	queries query.Registry
}

func newGRPCHandler(svc *Service, queries query.Registry) *grpcHandler {
	return &grpcHandler{svc: svc, queries: queries}
}

func (g *grpcHandler) ListMonitors(ctx context.Context, req *monitorsv1.ListMonitorsRequest) (*monitorsv1.ListMonitorsResponse, error) {
	for _, s := range req.Statuses {
		if !slices.Contains(models.Statuses, s) {
			return nil, grpcerr.InvalidArgument(ctx, "status must be one of "+strings.Join(models.Statuses, ", "))
		}
	}
	if req.Type != "" && !slices.Contains(models.SupportedMonitorTypes, req.Type) {
		return nil, grpcerr.InvalidArgument(ctx, "type must be one of "+strings.Join(models.SupportedMonitorTypes, ", "))
	}
	if req.Priority != "" && !slices.Contains(models.SupportedPriorities, req.Priority) {
		return nil, grpcerr.InvalidArgument(ctx, "priority must be one of "+strings.Join(models.SupportedPriorities, ", "))
	}
	limit, err := filterutil.Limit(int(req.Limit), defaultListLimit, maxListLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	res, err := g.svc.List(ctx, types.TenantFrom(ctx).TenantID, ListQuery{
		Statuses: req.Statuses,
		Type:     req.Type,
		Priority: req.Priority,
		Muted:    req.Muted,
		Search:   req.Search,
		Limit:    limit,
		Cursor:   req.Cursor,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list monitors")
	}
	return toProtoListMonitors(res), nil
}

func (g *grpcHandler) GetMonitor(ctx context.Context, req *monitorsv1.MonitorIDRequest) (*monitorsv1.Monitor, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	res, err := g.svc.GetByID(ctx, types.TenantFrom(ctx).TenantID, req.Id)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load monitor")
	}
	return toProtoMonitor(res), nil
}

func (g *grpcHandler) CreateMonitor(ctx context.Context, req *monitorsv1.CreateMonitorRequest) (*monitorsv1.Monitor, error) {
	if req.Spec == nil {
		return nil, grpcerr.InvalidArgument(ctx, "spec is required")
	}
	tenant := types.TenantFrom(ctx)
	res, err := g.svc.Create(ctx, tenant.TenantID, tenant.UserID, fromProtoMonitorSpec(req.Spec))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create monitor")
	}
	return toProtoMonitor(res), nil
}

func (g *grpcHandler) UpdateMonitor(ctx context.Context, req *monitorsv1.UpdateMonitorRequest) (*monitorsv1.Monitor, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if req.Spec == nil {
		return nil, grpcerr.InvalidArgument(ctx, "spec is required")
	}
	tenant := types.TenantFrom(ctx)
	res, err := g.svc.Update(ctx, tenant.TenantID, tenant.UserID, req.Id, fromProtoMonitorSpec(req.Spec))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to update monitor")
	}
	return toProtoMonitor(res), nil
}

func (g *grpcHandler) DeleteMonitor(ctx context.Context, req *monitorsv1.MonitorIDRequest) (*commonv1.DeletedResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.Delete(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to delete monitor")
	}
	return &commonv1.DeletedResponse{Deleted: req.Id}, nil
}

func (g *grpcHandler) MuteMonitor(ctx context.Context, req *monitorsv1.MuteMonitorRequest) (*commonv1.OKResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.Mute(ctx, types.TenantFrom(ctx).TenantID, req.Id, int(req.DurationSec)); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to mute monitor")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) UnmuteMonitor(ctx context.Context, req *monitorsv1.MonitorIDRequest) (*commonv1.OKResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	if err := g.svc.Unmute(ctx, types.TenantFrom(ctx).TenantID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to unmute monitor")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) AckMonitor(ctx context.Context, req *monitorsv1.MonitorIDRequest) (*commonv1.OKResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	tenant := types.TenantFrom(ctx)
	if err := g.svc.Ack(ctx, tenant.TenantID, tenant.UserID, req.Id); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to acknowledge monitor")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) TestMonitor(ctx context.Context, req *monitorsv1.MonitorIDRequest) (*monitorsv1.MonitorTestResult, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	res, err := g.svc.Test(ctx, types.TenantFrom(ctx).TenantID, req.Id, g.queries)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to test monitor")
	}
	return &monitorsv1.MonitorTestResult{
		Value:         res.Value,
		HasData:       res.HasData,
		WouldDecideAs: res.WouldDecideAs,
		Threshold:     res.Threshold,
	}, nil
}

func (g *grpcHandler) ListMonitorEvents(ctx context.Context, req *monitorsv1.ListMonitorEventsRequest) (*monitorsv1.MonitorEventsResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	limit, err := filterutil.Limit(int(req.Limit), defaultEventLimit, maxListLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	res, err := g.svc.Events(ctx, types.TenantFrom(ctx).TenantID, req.Id, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list monitor events")
	}
	return toProtoEvents(res), nil
}

func (g *grpcHandler) GetMonitorSeries(ctx context.Context, req *monitorsv1.MonitorWindowRequest) (*monitorsv1.MonitorSeriesResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	windowMs := req.WindowMs
	if windowMs <= 0 {
		windowMs = time.Hour.Milliseconds()
	}
	res, err := g.svc.Series(ctx, types.TenantFrom(ctx).TenantID, req.Id, g.queries, windowMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load monitor series")
	}
	return toProtoMonitorSeries(res), nil
}

func (g *grpcHandler) GetMonitorStatusTimeline(ctx context.Context, req *monitorsv1.MonitorWindowRequest) (*monitorsv1.StatusTimelineResponse, error) {
	if req.Id <= 0 {
		return nil, grpcerr.InvalidArgument(ctx, "invalid id")
	}
	windowMs := req.WindowMs
	if windowMs <= 0 {
		windowMs = (24 * time.Hour).Milliseconds()
	}
	res, err := g.svc.StatusTimeline(ctx, types.TenantFrom(ctx).TenantID, req.Id, windowMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load monitor status timeline")
	}
	return toProtoStatusTimeline(res), nil
}

func (g *grpcHandler) GetMonitorActivity(ctx context.Context, req *monitorsv1.MonitorActivityRequest) (*monitorsv1.MonitorEventsResponse, error) {
	limit, err := filterutil.Limit(int(req.Limit), defaultEventLimit, maxListLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	res, err := g.svc.Activity(ctx, types.TenantFrom(ctx).TenantID, req.SinceMs, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to load monitor activity")
	}
	return toProtoEvents(res), nil
}

func (g *grpcHandler) WatchMonitorEvents(req *monitorsv1.WatchMonitorEventsRequest, stream grpc.ServerStreamingServer[monitorsv1.WatchMonitorEventsResponse]) error {
	ctx := stream.Context()
	tenantID := types.TenantFrom(ctx).TenantID
	sinceMs := req.SinceMs
	if sinceMs <= 0 {
		sinceMs = time.Now().Add(-time.Minute).UnixMilli()
	}
	pollEvery := grpcutil.ClampPollInterval(time.Duration(req.PollIntervalMs) * time.Millisecond)
	deadline := time.Now().Add(grpcutil.StreamMaxLifetime)
	seen := make(map[int64]int64)
	lastSent := time.Now()

	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	for {
		var (
			events []MonitorEventResponse
			err    error
		)
		if req.MonitorId != nil && *req.MonitorId > 0 {
			events, err = g.svc.Events(ctx, tenantID, *req.MonitorId, 50)
		} else {
			events, err = g.svc.Activity(ctx, tenantID, sinceMs, 50)
		}
		if err != nil {
			return grpcerr.FromService(ctx, err, "Failed to watch monitor events")
		}
		maxMs := sinceMs
		sentAny := false
		for i := len(events) - 1; i >= 0; i-- {
			ev := events[i]
			if ev.StartedAtMs < sinceMs {
				continue
			}
			if _, dup := seen[ev.ID]; dup {
				continue
			}
			seen[ev.ID] = ev.StartedAtMs
			if ev.StartedAtMs > maxMs {
				maxMs = ev.StartedAtMs
			}
			if err := stream.Send(&monitorsv1.WatchMonitorEventsResponse{
				Event:    toProtoEvent(ev),
				CursorMs: maxMs,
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
			if err := stream.Send(&monitorsv1.WatchMonitorEventsResponse{CursorMs: sinceMs, Heartbeat: true}); err != nil {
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
