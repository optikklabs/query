package evaluator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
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

// Leave room in the shared ClickHouse pool for interactive queries.
const evalConcurrency = 8

type Service struct {
	repo       *Repository
	queries    query.Registry
	dispatcher *dispatch.Dispatcher
}

func NewService(repo *Repository, queries query.Registry, dispatcher *dispatch.Dispatcher) *Service {
	return &Service{repo: repo, queries: queries, dispatcher: dispatcher}
}

// Claim one worker wave at a time. Release failures before claiming more work.
func (s *Service) Tick(ctx context.Context, now time.Time) error {
	var err error
	var released int64
	claimed := 0
	var completed atomic.Int64
	var oldest, sinceSuccess time.Duration
	for ctx.Err() == nil {
		id := uuid.NewString()
		due, claimErr := s.repo.ClaimDue(ctx, id, now, evalConcurrency)
		claimed += len(due)
		var group errgroup.Group
		for _, job := range due {
			oldest = max(oldest, now.Sub(job.State.NextEvaluationAt))
			if last := job.State.LastEvaluatedAt; last.Valid {
				sinceSuccess = max(sinceSuccess, now.Sub(last.Time))
			}
			group.Go(func() error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err := s.evalOne(ctx, job, now); err != nil {
					return err
				}
				completed.Add(1)
				return nil
			})
		}
		if waveErr := group.Wait(); waveErr != nil || claimErr != nil {
			n, releaseErr := s.repo.release(ctx, id, now)
			released += n
			err = errors.Join(err, claimErr, waveErr, releaseErr)
			if claimErr != nil || releaseErr != nil {
				break
			}
		}
		if len(due) < evalConcurrency {
			break
		}
	}
	err = errors.Join(err, ctx.Err())
	if claimed > 0 || err != nil {
		slog.InfoContext(ctx, "alerting: tick",
			slog.Int("claimed", claimed), slog.Int64("completed", completed.Load()),
			slog.Int64("released", released), slog.Bool("timed_out", errors.Is(err, context.DeadlineExceeded)),
			slog.Duration("oldest_due", oldest), slog.Duration("since_last_success", sinceSuccess))
	}
	return err
}

func (s *Service) evalOne(ctx context.Context, due DueMonitor, now time.Time) error {
	m, state := due.Monitor, due.State
	backend, err := s.queries.For(m.Type)
	if err != nil {
		return err
	}
	res, err := backend.Scalar(ctx, m, now)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.WarnContext(ctx, "alerting: scalar eval failed", slog.Int64("monitor_id", m.ID), slog.Any("error", err))
		return s.repo.reschedule(ctx, due, nextEvaluation(m, now))
	}
	d := expr.Decide(state, m.Conditions, res.Value, res.HasData, m.RenotifyEverySec.Int64, now)
	args := buildUpdateArgs(ctx, m, state, d, res, now)
	var pending delivery
	if args.Pending.Valid {
		if err := json.Unmarshal([]byte(args.Pending.String), &pending); err != nil {
			return err
		}
	}
	if d.Transition || !state.LastEvaluatedAt.Valid {
		kind := models.EventRecovered
		switch d.NewStatus {
		case models.StatusAlert:
			kind = models.EventTriggered
		case models.StatusWarn:
			kind = models.EventWarning
		case models.StatusNoData:
			kind = models.EventNoData
		}
		args.Event = &models.MonitorEventRow{MonitorID: m.ID, TenantID: m.TenantID, Kind: kind, Value: args.CurrentValue,
			Threshold: sql.NullFloat64{Valid: res.HasData, Float64: expr.Threshold(m.Conditions, d)}, StartedAt: now}
		if !state.LastEvaluatedAt.Valid && kind == models.EventRecovered {
			args.Event.Note = sql.NullString{String: "initial", Valid: true}
		}
	}
	args.ClaimID = due.ClaimID
	if err := s.repo.UpdateState(ctx, args); err != nil {
		return err
	}
	if args.Deliver {
		pending.IDs = slices.DeleteFunc(pending.IDs, func(id int64) bool { return !slices.Contains(m.Notify.ChannelIDs, id) })
		return s.dispatchAll(ctx, due, &pending, now)
	}
	return nil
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

func nextEvaluation(m models.MonitorRow, now time.Time) time.Time {
	return now.Add(time.Duration(m.EvalEverySec) * time.Second)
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
	if d.Transition || state.AckedAt.Valid {
		args.Pending = sql.NullString{}
	}
	if d.ShouldNotify && !args.Pending.Valid {
		args.Pending = delivery{IDs: m.Notify.ChannelIDs, Payload: buildPayload(m, state.Status, res, d)}.encode(ctx)
	}
	args.Deliver = args.Pending.Valid && !isMuted(m, now)
	return args
}

func isMuted(m models.MonitorRow, now time.Time) bool {
	return m.MutedUntil.Valid && m.MutedUntil.Time.After(now)
}

func (s *Service) dispatchAll(ctx context.Context, due DueMonitor, pending *delivery, now time.Time) error {
	m := due.Monitor
	channels, err := s.repo.deliveryChannels(ctx, m.TenantID, pending.IDs)
	if err != nil {
		slog.WarnContext(ctx, "alerting: load channels failed", slog.Int64("monitor_id", m.ID), slog.Any("error", err))
		return err
	}
	for _, ch := range channels {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		enabled, err := s.repo.deliveryEnabled(ctx, due)
		if err != nil {
			return err
		}
		if !enabled {
			break
		}
		err = s.dispatcher.Dispatch(ctx, ch, pending.Payload)
		if err == nil {
			pending.IDs = slices.DeleteFunc(pending.IDs, func(id int64) bool { return id == ch.ID })
			if err := s.repo.saveDelivery(ctx, due, pending.encode(ctx), true, len(pending.IDs) == 0); err != nil {
				return err
			}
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
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(channels) > 0 && len(pending.IDs) == 0 {
		return nil
	}
	return s.repo.saveDelivery(ctx, due, pending.encode(ctx), false, true)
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
