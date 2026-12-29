package monitors

import (
	monitorsv1 "github.com/optikklabs/proto/gen/go/optikk/query/monitors/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
)

func toProtoListMonitors(res MonitorListResponse) *monitorsv1.ListMonitorsResponse {
	results := make([]*monitorsv1.Monitor, len(res.Results))
	for i, m := range res.Results {
		results[i] = toProtoMonitor(m)
	}
	return &monitorsv1.ListMonitorsResponse{
		Results: results,
		Counts: &monitorsv1.StatusCounts{
			Alert:  int32(res.Counts.Alert),
			Warn:   int32(res.Counts.Warn),
			Ok:     int32(res.Counts.OK),
			NoData: int32(res.Counts.NoData),
			Muted:  int32(res.Counts.Muted),
			Total:  int32(res.Counts.Total),
		},
		PageInfo: grpcutil.PageInfoToProto(res.PageInfo),
	}
}

func toProtoMonitorSeries(res SeriesResponse) *monitorsv1.MonitorSeriesResponse {
	points := make([]*monitorsv1.MonitorPoint, len(res.Points))
	for i, p := range res.Points {
		points[i] = &monitorsv1.MonitorPoint{TimeBucketMs: p.TimeBucketMs, Value: p.Value}
	}
	return &monitorsv1.MonitorSeriesResponse{
		Points:            points,
		AlertThreshold:    res.AlertThreshold,
		WarnThreshold:     res.WarnThreshold,
		RecoveryThreshold: res.RecoveryThreshold,
	}
}

func toProtoStatusTimeline(res StatusTimelineResponse) *monitorsv1.StatusTimelineResponse {
	bands := make([]*monitorsv1.StatusBand, len(res.Bands))
	for i, b := range res.Bands {
		bands[i] = &monitorsv1.StatusBand{
			Status:      b.Status,
			StartedAtMs: b.StartedAtMs,
			EndedAtMs:   b.EndedAtMs,
		}
	}
	return &monitorsv1.StatusTimelineResponse{
		Bands:       bands,
		StartedAtMs: res.StartedAtMs,
		EndedAtMs:   res.EndedAtMs,
	}
}

func fromProtoMonitorSpec(s *monitorsv1.MonitorSpec) CreateMonitorRequest {
	var scope models.Scope
	if s.Scope != nil && len(s.Scope.Tags) > 0 {
		scope.Tags = make([]models.ScopeTag, len(s.Scope.Tags))
		for i, tag := range s.Scope.Tags {
			scope.Tags[i] = models.ScopeTag{Key: tag.Key, Value: tag.Value}
		}
	}
	var q models.MonitorQuery
	if s.Query != nil {
		if s.Query.Metric != nil {
			q.Metric = &models.MetricQuery{
				Metric:      s.Query.Metric.Metric,
				Aggregation: s.Query.Metric.Aggregation,
				WindowSec:   int(s.Query.Metric.WindowSec),
			}
		}
		if s.Query.Apm != nil {
			q.APM = &models.APMQuery{
				Service:   s.Query.Apm.Service,
				Resource:  s.Query.Apm.Resource,
				Track:     s.Query.Apm.Track,
				WindowSec: int(s.Query.Apm.WindowSec),
			}
		}
		if s.Query.Log != nil {
			q.Log = &models.LogQuery{
				Query:     s.Query.Log.Query,
				WindowSec: int(s.Query.Log.WindowSec),
			}
		}
	}
	var cond models.Conditions
	if s.Conditions != nil {
		cond = models.Conditions{
			Comparator:        s.Conditions.Comparator,
			AlertThreshold:    s.Conditions.AlertThreshold,
			WarnThreshold:     s.Conditions.WarnThreshold,
			RecoveryThreshold: s.Conditions.RecoveryThreshold,
			NoDataAfterSec:    int(s.Conditions.NoDataAfterSec),
			NoDataAs:          s.Conditions.NoDataAs,
			MinSample:         grpcutil.Int32PtrToInt(s.Conditions.MinSample),
		}
	}
	var notify models.NotifyTargets
	if s.Notify != nil {
		notify.ChannelIDs = s.Notify.ChannelIds
	}
	return CreateMonitorRequest{
		Name:             s.Name,
		Type:             s.Type,
		Priority:         s.Priority,
		Scope:            scope,
		Query:            q,
		Conditions:       cond,
		Notify:           notify,
		MessageBody:      s.MessageBody,
		RunbookURL:       s.RunbookUrl,
		Tags:             s.Tags,
		EvalEverySec:     int(s.EvalEverySec),
		RenotifyEverySec: grpcutil.Int32PtrToInt(s.RenotifyEverySec),
	}
}

func toProtoMonitor(m MonitorResponse) *monitorsv1.Monitor {
	var scope *monitorsv1.MonitorScope
	if len(m.Scope.Tags) > 0 {
		tags := make([]*monitorsv1.ScopeTag, len(m.Scope.Tags))
		for i, t := range m.Scope.Tags {
			tags[i] = &monitorsv1.ScopeTag{Key: t.Key, Value: t.Value}
		}
		scope = &monitorsv1.MonitorScope{Tags: tags}
	} else {
		scope = &monitorsv1.MonitorScope{}
	}
	pq := &monitorsv1.MonitorQuery{}
	if m.Query.Metric != nil {
		pq.Metric = &monitorsv1.MetricMonitorQuery{
			Metric:      m.Query.Metric.Metric,
			Aggregation: m.Query.Metric.Aggregation,
			WindowSec:   int32(m.Query.Metric.WindowSec),
		}
	}
	if m.Query.APM != nil {
		pq.Apm = &monitorsv1.APMMonitorQuery{
			Service:   m.Query.APM.Service,
			Resource:  m.Query.APM.Resource,
			Track:     m.Query.APM.Track,
			WindowSec: int32(m.Query.APM.WindowSec),
		}
	}
	if m.Query.Log != nil {
		pq.Log = &monitorsv1.LogMonitorQuery{
			Query:     m.Query.Log.Query,
			WindowSec: int32(m.Query.Log.WindowSec),
		}
	}
	cond := &monitorsv1.MonitorConditions{
		Comparator:        m.Conditions.Comparator,
		AlertThreshold:    m.Conditions.AlertThreshold,
		WarnThreshold:     m.Conditions.WarnThreshold,
		RecoveryThreshold: m.Conditions.RecoveryThreshold,
		NoDataAfterSec:    int32(m.Conditions.NoDataAfterSec),
		NoDataAs:          m.Conditions.NoDataAs,
		MinSample:         grpcutil.IntPtrToInt32(m.Conditions.MinSample),
	}
	notify := &monitorsv1.NotifyTargets{ChannelIds: m.Notify.ChannelIDs}
	return &monitorsv1.Monitor{
		Id:                m.ID,
		Name:              m.Name,
		Type:              m.Type,
		Priority:          m.Priority,
		Status:            m.Status,
		CurrentValue:      m.CurrentValue,
		Scope:             scope,
		Query:             pq,
		Conditions:        cond,
		Notify:            notify,
		MessageBody:       m.MessageBody,
		RunbookUrl:        m.RunbookURL,
		Tags:              m.Tags,
		EvalEverySec:      int32(m.EvalEverySec),
		RenotifyEverySec:  grpcutil.IntPtrToInt32(m.RenotifyEverySec),
		MutedUntilMs:      m.MutedUntilMs,
		Active:            m.Active,
		AckedByUserId:     m.AckedByUserID,
		AckedAtMs:         m.AckedAtMs,
		LastEvaluatedAtMs: m.LastEvaluatedAtMs,
		TriggeredAtMs:     m.TriggeredAtMs,
		CreatedAtMs:       m.CreatedAtMs,
		UpdatedAtMs:       m.UpdatedAtMs,
	}
}

func toProtoEvent(e MonitorEventResponse) *monitorsv1.MonitorEvent {
	return &monitorsv1.MonitorEvent{
		Id:          e.ID,
		MonitorId:   e.MonitorID,
		MonitorName: e.MonitorName,
		Kind:        e.Kind,
		Value:       e.Value,
		Threshold:   e.Threshold,
		PeakValue:   e.PeakValue,
		ResolvedBy:  e.ResolvedBy,
		Note:        e.Note,
		StartedAtMs: e.StartedAtMs,
		EndedAtMs:   e.EndedAtMs,
	}
}

func toProtoEvents(items []MonitorEventResponse) *monitorsv1.MonitorEventsResponse {
	out := make([]*monitorsv1.MonitorEvent, len(items))
	for i, e := range items {
		out[i] = toProtoEvent(e)
	}
	return &monitorsv1.MonitorEventsResponse{Items: out}
}
