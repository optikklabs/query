package evaluator

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/optikklabs/query/internal/modules/alerting/monitors"
	"github.com/optikklabs/query/internal/modules/alerting/shared/dispatch"
	"github.com/optikklabs/query/internal/modules/alerting/shared/expr"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
)

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func TestBuildUpdateArgsTriggeredAt(t *testing.T) {
	m := models.MonitorRow{ID: 1, EvalEverySec: 30}
	res := query.ScalarResult{Value: 5, HasData: true}
	earlier := sql.NullTime{Valid: true, Time: now.Add(-time.Hour)}

	fresh := buildUpdateArgs(t.Context(), m, models.MonitorStateRow{Status: "ok"}, expr.Decision{NewStatus: "alert"}, res, now)
	if !fresh.TriggeredAt.Valid || !fresh.TriggeredAt.Time.Equal(now) {
		t.Fatalf("new alert TriggeredAt = %+v, want now", fresh.TriggeredAt)
	}

	ongoing := buildUpdateArgs(t.Context(), m, models.MonitorStateRow{Status: "alert", TriggeredAt: earlier}, expr.Decision{NewStatus: "alert"}, res, now)
	if ongoing.TriggeredAt != earlier {
		t.Fatalf("ongoing alert TriggeredAt = %+v, want %+v", ongoing.TriggeredAt, earlier)
	}

	recovered := buildUpdateArgs(t.Context(), m, models.MonitorStateRow{Status: "alert", TriggeredAt: earlier}, expr.Decision{NewStatus: "ok", ShouldNotify: true}, res, now)
	if recovered.TriggeredAt.Valid || recovered.Pending.Valid {
		t.Fatalf("recovered args = %+v", recovered)
	}
}

func TestBuildPayload(t *testing.T) {
	alert := 10.0
	m := models.MonitorRow{
		Name:       "High errors",
		Priority:   "P1",
		Scope:      models.Scope{Tags: []models.ScopeTag{{Key: "service", Value: "api"}, {Key: "env", Value: "prod"}}},
		Conditions: models.Conditions{AlertThreshold: &alert},
	}
	p := buildPayload(m, "ok", query.ScalarResult{Value: 12.5, HasData: true}, expr.Decision{NewStatus: "alert"})
	if p.Transition != "ok->alert" || !p.IsAlert || p.IsRecovery || p.Threshold != 10 {
		t.Fatalf("payload = %+v", p)
	}
	if p.ScopeSummary != "service:api env:prod" {
		t.Fatalf("scope = %q", p.ScopeSummary)
	}
	if p.Message == "" {
		t.Fatal("empty default message")
	}
}

func TestMutedWarningAndRetry(t *testing.T) {
	m := models.MonitorRow{MutedUntil: sql.NullTime{Time: now.Add(time.Minute), Valid: true}, Conditions: models.Conditions{WarnThreshold: new(8.0), AlertThreshold: new(10.0)}}
	m.Notify.ChannelIDs = []int64{1}
	d := expr.Decision{Transition: true, NewStatus: "warn", ShouldNotify: true}
	sample := query.ScalarResult{HasData: true, Value: 9}
	args := buildUpdateArgs(t.Context(), m, models.MonitorStateRow{Status: "ok"}, d, sample, now)
	if args.Deliver || !args.Pending.Valid || buildPayload(m, "ok", sample, d).Threshold != 8 {
		t.Fatal(args)
	}
	state := models.MonitorStateRow{Status: "warn", Pending: args.Pending}
	retry := buildUpdateArgs(t.Context(), m, state, expr.Decision{NewStatus: "warn"}, sample, now.Add(time.Minute))
	if !retry.Deliver || retry.Pending != args.Pending {
		t.Fatal(retry)
	}
	missing := buildPayload(m, "warn", query.ScalarResult{}, expr.Decision{NewStatus: "alert"})
	if !missing.Missing || missing.Threshold != 0 {
		t.Fatal(missing)
	}
}

type constantMetric struct{ query.Backend }

func (constantMetric) Scalar(context.Context, models.MonitorRow, time.Time) (query.ScalarResult, error) {
	return query.ScalarResult{Value: 12, HasData: true}, nil
}

func TestSchemaPendingDelivery(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_MYSQL")
	if addr == "" {
		t.Skip("requires disposable query schema")
	}
	db, err := sql.Open("mysql", "root:localdev@tcp("+addr+")/optikk?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var attempts, fast atomic.Int32
	slow, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			cancel()
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	ctx := t.Context()
	exec := func(stmt string, args ...any) sql.Result {
		t.Helper()
		r, err := db.ExecContext(ctx, stmt, args...)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { fast.Add(1) }))
	defer first.Close()
	firstID, err := exec("INSERT INTO notification_channels (tenant_id,name,type,config_json) VALUES(1,'first','slack',JSON_OBJECT('webhookUrl',?))", first.URL).LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	channel, err := exec("INSERT INTO notification_channels (tenant_id,name,type,config_json) VALUES(1,'test','slack',JSON_OBJECT('webhookUrl',?))", server.URL).LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	id, err := exec(`INSERT INTO monitors (tenant_id,name,type,scope_json,query_json,conditions_json,notify_json,muted_until)
 VALUES (1,'test','metric','{}','{}','{"comparator":"above","alertThreshold":10}',JSON_OBJECT('channelIds',JSON_ARRAY(CAST(? AS SIGNED),CAST(? AS SIGNED))),UTC_TIMESTAMP()+INTERVAL 1 DAY)`, firstID, channel).LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO monitor_state(monitor_id,next_evaluation_at) VALUES (?,UTC_TIMESTAMP())", id)
	repo := NewRepository(db)
	svc := NewService(repo, query.Registry{Metric: constantMetric{}}, dispatch.NewDefaultDispatcher())
	for n := range 3 {
		if n == 1 {
			exec("UPDATE monitors SET muted_until=NULL WHERE id=?", id)
		}
		exec("UPDATE monitor_state SET claimed_by='test',claimed_until=UTC_TIMESTAMP()+INTERVAL 5 MINUTE WHERE monitor_id=?", id)
		var row models.MonitorWithStateRow
		if err := repo.db.GetContext(ctx, &row, "SELECT "+models.MonitorWithStateColumns+" FROM monitors m JOIN monitor_state s ON s.monitor_id=m.id WHERE m.id=?", id); err != nil {
			t.Fatal(err)
		}
		run := ctx
		if n == 1 {
			run = slow
		}
		err = svc.evalOne(run, DueMonitor{ClaimID: "test", Monitor: row.MonitorRow, State: row.MonitorStateRow}, time.Now().UTC())
		if (n == 1 && !errors.Is(err, context.Canceled)) || (n != 1 && err != nil) {
			t.Fatal(err)
		}
		var pending, notified bool
		if err := db.QueryRowContext(ctx, "SELECT pending_json IS NOT NULL,last_notified_at IS NOT NULL FROM monitor_state WHERE monitor_id=?", id).Scan(&pending, &notified); err != nil {
			t.Fatal(err)
		}
		if attempts.Load() != int32(n) || pending != (n < 2) || notified != (n > 0) || fast.Load() != min(int32(n), 1) {
			t.Fatalf("step %d: attempts %d pending %t notified %t", n, attempts.Load(), pending, notified)
		}
	}

	monitorRepo := monitors.NewRepository(db)
	if err := monitorRepo.Ack(ctx, id, 1, 23, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	_, state, err := monitorRepo.GetByID(ctx, id, 1)
	if err != nil || state.AckedByUserID.Int64 != 23 || state.Pending.Valid {
		t.Fatal(state, err)
	}
	cond := models.Conditions{Comparator: "above", AlertThreshold: new(10.0)}
	later := time.Now().UTC().Add(time.Hour)
	if expr.Decide(state, cond, 12, true, 60, later).ShouldNotify {
		t.Fatal("acknowledged monitor sent reminder")
	}
	if !expr.Decide(state, cond, 3, true, 60, later).ShouldNotify {
		t.Fatal("missing recovery notification")
	}
	exec("UPDATE monitor_state SET claimed_by='test',claimed_until=UTC_TIMESTAMP()+INTERVAL 5 MINUTE WHERE monitor_id=?", id)
	due := DueMonitor{Monitor: models.MonitorRow{ID: id}, ClaimID: "test"}
	if err := repo.reschedule(ctx, due, later); err != nil {
		t.Fatal(err)
	}
	_, got, err := monitorRepo.GetByID(ctx, id, 1)
	if err != nil || got.LastEvaluatedAt != state.LastEvaluatedAt || got.EvaluationCount != state.EvaluationCount || got.Status != state.Status || got.Pending != state.Pending || got.TriggeredAt != state.TriggeredAt || got.CurrentValue != state.CurrentValue || got.NoDataSince != state.NoDataSince || got.NextEvaluationAt.Unix() != later.Unix() {
		t.Fatalf("reschedule changed state: %+v %v", got, err)
	}
	exec("UPDATE monitor_state SET claimed_by='test',claimed_until=UTC_TIMESTAMP()+INTERVAL 5 MINUTE WHERE monitor_id=?", id)
	args := UpdateStateArgs{MonitorID: id, PrevStatus: "alert", NewStatus: "ok", LastEvaluatedAt: time.Now().UTC(), NextEvaluationAt: later, ClaimID: "test",
		Event: &models.MonitorEventRow{MonitorID: id, TenantID: 1, Kind: "invalid", StartedAt: time.Now().UTC()}}
	if err := repo.UpdateState(ctx, args); err == nil {
		t.Fatal("invalid event committed")
	}
	_, state, err = monitorRepo.GetByID(ctx, id, 1)
	if err != nil || state.Status != "alert" || !state.AckedAt.Valid {
		t.Fatal("state not rolled back", state, err)
	}
	args.Event.Kind = models.EventRecovered
	if err := repo.UpdateState(ctx, args); err != nil {
		t.Fatal(err)
	}
	_, state, err = monitorRepo.GetByID(ctx, id, 1)
	if err != nil || state.AckedAt.Valid || state.AckedByUserID.Valid {
		t.Fatal("acknowledgement survived recovery", state, err)
	}
}
