package evaluator

import (
	"context"
	"database/sql"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/optikklabs/query/internal/modules/alerting/monitors"
	"github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
)

type blockedMetric struct {
	query.Backend
	started atomic.Int32
}

func (m *blockedMetric) Scalar(ctx context.Context, mon models.MonitorRow, _ time.Time) (query.ScalarResult, error) {
	if ctx.Err() == nil {
		m.started.Add(1)
	}
	if mon.TenantID == 191 {
		<-ctx.Done()
		return query.ScalarResult{}, ctx.Err()
	}
	return query.ScalarResult{HasData: true, Value: 3}, nil
}

func TestSchemaSlowTenant(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_MYSQL")
	if addr == "" {
		t.Skip("run with the disposable database harness")
	}
	db, err := sql.Open("mysql", "root:localdev@tcp("+addr+")/optikk?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var firstID, fastID int64
	for i := range 17 {
		tenant := 191
		if i == 16 {
			tenant = 192
		}
		r, err := db.ExecContext(t.Context(), "INSERT INTO monitors (tenant_id,name,type,scope_json,query_json,conditions_json,notify_json) VALUES (?,'audit','metric','{}','{}','{\"comparator\":\"above\",\"alertThreshold\":10}','{}')", tenant)
		if err != nil {
			t.Fatal(err)
		}
		id, err := r.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstID = id
		}
		if tenant == 192 {
			fastID = id
		}
		if _, err = db.ExecContext(t.Context(), "INSERT INTO monitor_state(monitor_id,next_evaluation_at) VALUES (?,UTC_TIMESTAMP()-INTERVAL 1 DAY)", id); err != nil {
			t.Fatal(err)
		}
	}
	timeline := monitors.NewService(monitors.NewRepository(db), nil)
	check := func(status string) {
		t.Helper()
		res, err := timeline.StatusTimeline(t.Context(), 192, fastID, time.Hour.Milliseconds())
		if err != nil || len(res.Bands) == 0 || res.Bands[len(res.Bands)-1].Status != status || res.StartedAtMs < time.Now().Add(-time.Minute).UnixMilli() {
			t.Fatalf("timeline %+v %v", res, err)
		}
	}
	check("unevaluated")
	backend := &blockedMetric{}
	svc := NewService(NewRepository(db), query.Registry{Metric: backend}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	tickErr := svc.Tick(ctx, time.Now().UTC())
	check("ok")
	var secs, evals int
	if err = db.QueryRowContext(t.Context(), "SELECT COALESCE(TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(),s.claimed_until),0),s.evaluation_count FROM monitor_state s JOIN monitors m ON s.monitor_id=m.id WHERE m.tenant_id=192").Scan(&secs, &evals); err != nil {
		t.Fatal(err)
	}
	var leased int
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM monitor_state s JOIN monitors m ON m.id=s.monitor_id WHERE m.tenant_id=191 AND claimed_by IS NOT NULL`).Scan(&leased); err != nil || leased != 0 {
		t.Fatal(leased, err)
	}
	if secs != 0 || evals != 1 || tickErr == nil || backend.started.Load() > evalConcurrency {
		t.Fatalf("started=%d tick=%v evaluations=%d remaining=%d", backend.started.Load(), tickErr, evals, secs)
	}

	// A bad pending delivery in the first wave must not block the next wave.
	if _, err := db.ExecContext(t.Context(), `UPDATE monitor_state s JOIN monitors m ON m.id=s.monitor_id
		SET s.status='alert', s.next_evaluation_at=UTC_TIMESTAMP()-INTERVAL 1 DAY,
		s.pending_json=IF(s.monitor_id=?,JSON_OBJECT('ids','invalid'),NULL)
		WHERE m.tenant_id=191`, firstID); err != nil {
		t.Fatal(err)
	}
	svc.queries.Metric = constantMetric{}
	retryCtx, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	tickErr = svc.Tick(retryCtx, time.Now().UTC())
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM monitor_state s JOIN monitors m ON m.id=s.monitor_id
		WHERE m.tenant_id=191 AND s.evaluation_count=1 AND s.claimed_by IS NULL`).Scan(&evals); err != nil {
		t.Fatal(err)
	}
	if tickErr == nil || retryCtx.Err() != nil || evals != 15 {
		t.Fatalf("tick=%v, evaluated %d of 15 healthy monitors", tickErr, evals)
	}
}
