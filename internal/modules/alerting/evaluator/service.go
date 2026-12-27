package evaluator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/infra/metrics"
	"github.com/optikklabs/query/internal/modules/alerting/shared/dispatch"
	"github.com/optikklabs/query/internal/modules/alerting/shared/expr"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
	tmpl "github.com/optikklabs/query/internal/modules/alerting/shared/template"
)

const (
	// claimBatch caps how many due monitors one tick claims.
	claimBatch = 500
	// evalConcurrency caps how many monitors one tick evaluates at once.
	evalConcurrency = 16
)

type Service struct {
	repo       *Repository
	queries    query.Registry
	dispatcher *dispatch.Dispatcher
}

func NewService(repo *Repository, queries query.Registry, dispatcher *dispatch.Dispatcher) *Service {
	return &Service{repo: repo, queries: queries, dispatcher: dispatcher}
}

// Tick claims the monitors due at now and evaluates them concurrently.
func (s *Service) Tick(ctx context.Context, now time.Time) error {
	due, err := s.repo.ClaimDue(ctx, uuid.NewString(), now, claimBatch)
	if err != nil {
		return err
	}
	var g errgroup.Group
	g.SetLimit(evalConcurrency)
	for _, m := range due {
		g.Go(func() error {
			s.evalOne(ctx, m, now)
			return nil
		})
	}
	return g.Wait()
}

func (s *Service) evalOne(ctx context.Context, due DueMonitor, now time.Time) {
	m, state := due.Monitor, due.State
	backend, err := s.queries.For(m.Type)
	if err != nil {
		slog.WarnContext(ctx, "alerting: no query backend for type", slog.String("type", m.Type), slog.Int64("monitor_id", m.ID))
		return
	}
	res, err := backend.Scalar(ctx, m, now)
	if err != nil {
		slog.WarnContext(ctx, "alerting: scalar eval failed", slog.Int64("monitor_id", m.ID), slog.Any("error", err))
		s.updateState(ctx, due, rescheduleOnly(m, state, now))
		return
	}

	d := expr.Decide(state, m.Conditions, res.Value, res.HasData, m.RenotifyEverySec.Int64, now)
	args := buildUpdateArgs(ctx, m, state, d, res, now)
	var pending delivery
	if args.Pending.Valid {
		if err := json.Unmarshal([]byte(args.Pending.String), &pending); err != nil {
			slog.ErrorContext(ctx, "invalid pending notification", slog.Any("error", err))
			return
		}
	}
	if !s.updateState(ctx, due, args) {
		return
	}

	if d.Transition && (d.NewStatus != models.StatusOK || d.IsRecovery || state.NoDataSince.Valid) {
		kind := models.EventRecovered
		switch d.NewStatus {
		case models.StatusAlert:
			kind = models.EventTriggered
		case models.StatusWarn:
			kind = models.EventWarning
		case models.StatusNoData:
			kind = models.EventNoData
		}
		s.recordEvent(ctx, m, kind, res, d, now)
	}
	if args.Deliver {
		pending.IDs = slices.DeleteFunc(pending.IDs, func(id int64) bool { return !slices.Contains(m.Notify.ChannelIDs, id) })
		delivered := s.dispatchAll(ctx, due, &pending, now)
		if err := s.repo.finishDelivery(ctx, due, pending.encode(ctx), delivered); err != nil {
			slog.ErrorContext(ctx, "save delivery result", slog.Any("error", err))
		}
	}
}

type delivery struct {
	IDs     []int64          `json:"ids"`
	Payload dispatch.Payload `json:"payload"`
}

func (p delivery) encode(ctx context.Context) sql.NullString {
	if len(p.IDs) == 0 {
		return sql.NullString{}
	}
	b, err := json.Marshal(p)
	if err != nil {
		slog.ErrorContext(ctx, "encode pending delivery", slog.Any("error", err))
		return sql.NullString{}
	}
	return sql.NullString{Valid: true, String: string(b)}
}

// updateState reports whether args were applied; a monitor whose status
// changed under us was evaluated elsewhere, so its side effects are skipped.
func (s *Service) updateState(ctx context.Context, due DueMonitor, args UpdateStateArgs) bool {
	m := due.Monitor
	args.ClaimID = due.ClaimID
	err := s.repo.UpdateState(ctx, args)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		slog.InfoContext(ctx, "alerting: state changed concurrently, skipping", slog.Int64("monitor_id", m.ID))
		return false
	case err != nil:
		slog.WarnContext(ctx, "alerting: update state failed", slog.Int64("monitor_id", m.ID), slog.Any("error", err))
		return false
	}
	return true
}

func nextEvaluation(m models.MonitorRow, now time.Time) time.Time {
	return now.Add(time.Duration(m.EvalEverySec) * time.Second)
}

// rescheduleOnly keeps the monitor's state as it is and only schedules the
// next evaluation, for ticks where the query itself failed.
func rescheduleOnly(m models.MonitorRow, state models.MonitorStateRow, now time.Time) UpdateStateArgs {
	return UpdateStateArgs{
		MonitorID:        m.ID,
		PrevStatus:       state.Status,
		NewStatus:        state.Status,
		CurrentValue:     state.CurrentValue,
		LastEvaluatedAt:  now,
		NextEvaluationAt: nextEvaluation(m, now),
		TriggeredAt:      state.TriggeredAt,
		NoDataSince:      state.NoDataSince,
		Pending:          state.Pending,
	}
}

func buildUpdateArgs(ctx context.Context, m models.MonitorRow, state models.MonitorStateRow, d expr.Decision, res query.ScalarResult, now time.Time) UpdateStateArgs {
	args := UpdateStateArgs{
		MonitorID:        m.ID,
		PrevStatus:       state.Status,
		NewStatus:        d.NewStatus,
		CurrentValue:     sql.NullFloat64{Valid: res.HasData, Float64: res.Value},
		LastEvaluatedAt:  now,
		NextEvaluationAt: nextEvaluation(m, now),
		NoDataSince:      d.NoDataSince,
		Pending:          state.Pending,
	}
	if models.IsFiring(d.NewStatus) {
		args.TriggeredAt = state.TriggeredAt
		if !args.TriggeredAt.Valid {
			args.TriggeredAt = sql.NullTime{Valid: true, Time: now}
		}
	}
	if d.Transition {
		args.Pending = sql.NullString{}
	}
	if d.ShouldNotify && !args.Pending.Valid {
		args.Pending = delivery{IDs: m.Notify.ChannelIDs, Payload: buildPayload(m, state.Status, res, d)}.encode(ctx)
	}
	args.Deliver = args.Pending.Valid && !isMuted(m, now)
	return args
}

func (s *Service) recordEvent(ctx context.Context, m models.MonitorRow, kind string, res query.ScalarResult, d expr.Decision, now time.Time) {
	err := s.repo.InsertEvent(ctx, models.MonitorEventRow{
		MonitorID: m.ID, TenantID: m.TenantID, Kind: kind,
		Value:     sql.NullFloat64{Valid: res.HasData, Float64: res.Value},
		Threshold: sql.NullFloat64{Valid: res.HasData, Float64: expr.Threshold(m.Conditions, d)},
		StartedAt: now,
	})
	if err != nil {
		metrics.AlertingAuditWriteFailures.WithLabelValues("event").Inc()
		slog.WarnContext(ctx, "alerting: insert event failed",
			slog.Int64("monitor_id", m.ID), slog.String("kind", kind), slog.Any("error", err))
	}
}

func isMuted(m models.MonitorRow, now time.Time) bool {
	return m.MutedUntil.Valid && m.MutedUntil.Time.After(now)
}

func (s *Service) dispatchAll(ctx context.Context, due DueMonitor, pending *delivery, now time.Time) bool {
	delivered := false
	m := due.Monitor
	channels, err := s.repo.deliveryChannels(ctx, due, pending.IDs)
	if err != nil {
		slog.WarnContext(ctx, "alerting: load channels failed", slog.Int64("monitor_id", m.ID), slog.Any("error", err))
		return false
	}
	for _, ch := range channels {
		err := s.dispatcher.Dispatch(ctx, ch, pending.Payload)
		if err == nil {
			delivered = true
			pending.IDs = slices.DeleteFunc(pending.IDs, func(id int64) bool { return id == ch.ID })
		} else {
			metrics.AlertingDispatchFailures.WithLabelValues(ch.Type).Inc()
			slog.WarnContext(ctx, "alerting: dispatch failed",
				slog.Int64("monitor_id", m.ID),
				slog.Int64("channel_id", ch.ID),
				slog.String("channel_type", ch.Type),
				slog.Any("error", err))
		}
		if err := s.repo.MarkChannelDelivered(ctx, ch.ID, now, err); err != nil {
			metrics.AlertingAuditWriteFailures.WithLabelValues("delivery").Inc()
			slog.WarnContext(ctx, "alerting: mark delivered failed",
				slog.Int64("monitor_id", m.ID), slog.Int64("channel_id", ch.ID), slog.Any("error", err))
		}
	}
	return delivered
}

func buildPayload(m models.MonitorRow, prevStatus string, res query.ScalarResult, d expr.Decision) dispatch.Payload {
	threshold := expr.Threshold(m.Conditions, d)
	if !res.HasData {
		return dispatch.Payload{MonitorName: m.Name, Priority: m.Priority, Transition: prevStatus + "->" + d.NewStatus, Status: d.NewStatus, Message: m.Name + " — no data", Missing: true, IsAlert: d.NewStatus == models.StatusAlert, IsRecovery: d.IsRecovery}
	}
	scopeSummary := summarizeScope(m.Scope)
	return dispatch.Payload{
		MonitorName:  m.Name,
		Priority:     m.Priority,
		Transition:   prevStatus + "->" + d.NewStatus,
		Status:       d.NewStatus,
		Value:        res.Value,
		Threshold:    threshold,
		ScopeSummary: scopeSummary,
		Message:      renderMessageBody(m, res.Value, threshold, scopeSummary, d),
		IsAlert:      d.NewStatus == models.StatusAlert,
		IsWarning:    d.NewStatus == models.StatusWarn,
		IsRecovery:   d.IsRecovery,
	}
}

func summarizeScope(scope models.Scope) string {
	parts := make([]string, 0, len(scope.Tags))
	for _, t := range scope.Tags {
		parts = append(parts, t.Key+":"+t.Value)
	}
	return strings.Join(parts, " ")
}

func renderMessageBody(m models.MonitorRow, value, threshold float64, scopeSummary string, d expr.Decision) string {
	body := m.MessageBody.String
	if strings.TrimSpace(body) == "" {
		return defaultMessage(m, value, threshold, d)
	}
	return tmpl.Render(body, tmpl.Vars{
		Values: map[string]string{
			"value":        tmpl.FormatFloat(value),
			"threshold":    tmpl.FormatFloat(threshold),
			"service.name": serviceFromScope(m.Scope),
			"monitor.name": m.Name,
			"scope":        scopeSummary,
		},
		IsAlert:    d.NewStatus == models.StatusAlert,
		IsWarning:  d.NewStatus == models.StatusWarn,
		IsRecovery: d.IsRecovery,
	})
}

func defaultMessage(m models.MonitorRow, value, threshold float64, d expr.Decision) string {
	verb := "triggered"
	if d.IsRecovery {
		verb = "recovered"
	} else if d.NewStatus == models.StatusWarn {
		verb = "warning"
	}
	return m.Name + " " + verb + " — value " + tmpl.FormatFloat(value) + " vs threshold " + tmpl.FormatFloat(threshold)
}

func serviceFromScope(scope models.Scope) string {
	for _, t := range scope.Tags {
		if t.Key == "service" {
			return t.Value
		}
	}
	return ""
}
