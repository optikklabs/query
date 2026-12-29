package evaluator

import (
	"context"
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/alerting/shared/channels"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
)

type Repository struct {
	db *sqlx.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: sqlx.NewDb(db, "mysql")}
}

type DueMonitor struct {
	ClaimID string
	Monitor models.MonitorRow
	State   models.MonitorStateRow
}

type UpdateStateArgs struct {
	Event            *models.MonitorEventRow
	MonitorID        int64
	PrevStatus       string
	NewStatus        string
	CurrentValue     sql.NullFloat64
	LastEvaluatedAt  time.Time
	NextEvaluationAt time.Time
	TriggeredAt      sql.NullTime
	Pending          sql.NullString
	Deliver          bool
	NoDataSince      sql.NullTime
	ClaimID          string
}

const claimLease = 5 * time.Minute

func (r *Repository) ClaimDue(ctx context.Context, claimID string, now time.Time, limit int) ([]DueMonitor, error) {
	// Rank each tenant's oldest job first, then its second oldest, etc.
	// Recheck eligibility in the UPDATE in case another worker won the rows.
	const claim = `
        UPDATE optikk.monitor_state s
        JOIN (
          SELECT s.monitor_id FROM optikk.monitor_state s
          JOIN optikk.monitors m ON m.id=s.monitor_id
          WHERE m.active AND s.next_evaluation_at<=? AND (s.claimed_until IS NULL OR s.claimed_until<?)
          ORDER BY ROW_NUMBER() OVER (PARTITION BY m.tenant_id ORDER BY s.next_evaluation_at,s.monitor_id),
                   s.next_evaluation_at,s.monitor_id
          LIMIT ?
        ) due ON due.monitor_id=s.monitor_id
        SET s.claimed_by=?, s.claimed_until=?
        WHERE s.next_evaluation_at<=? AND (s.claimed_until IS NULL OR s.claimed_until<?)`
	res, err := dbutil.ExecSQL(ctx, r.db, "evaluator.ClaimDue", claim, now, now, limit, claimID, now.Add(claimLease), now, now)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}

	query := `SELECT ` + models.MonitorWithStateColumns + `
		FROM optikk.monitors m
		JOIN optikk.monitor_state s ON s.monitor_id = m.id
		WHERE s.claimed_by = ?
		ORDER BY s.next_evaluation_at, s.monitor_id`
	var rows []models.MonitorWithStateRow
	if err := dbutil.SelectSQL(ctx, r.db, "evaluator.LoadClaimed", &rows, query, claimID); err != nil {
		return nil, err
	}
	out := make([]DueMonitor, 0, len(rows))
	for _, row := range rows {
		out = append(out, DueMonitor{ClaimID: claimID, Monitor: row.MonitorRow, State: row.MonitorStateRow})
	}
	return out, nil
}

// Move unfinished evaluations behind older due jobs. A committed transition
// already has a future schedule, which must survive a delivery timeout.
func (r *Repository) release(ctx context.Context, claimID string, now time.Time) (int64, error) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	res, err := dbutil.ExecSQL(cleanup, r.db, "evaluator.release", `UPDATE optikk.monitor_state
        SET next_evaluation_at=GREATEST(next_evaluation_at,?),
            claimed_by=NULL,claimed_until=NULL WHERE claimed_by=?`, now.Add(time.Second), claimID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Failed queries advance the schedule without counting as successful evaluations.
func (r *Repository) reschedule(ctx context.Context, due DueMonitor, next time.Time) error {
	return dbutil.ExecMatched(ctx, r.db, "evaluator.reschedule", `
  UPDATE optikk.monitor_state
  SET next_evaluation_at=?,claimed_by=NULL,claimed_until=NULL
  WHERE monitor_id=? AND claimed_by=? AND claimed_until>UTC_TIMESTAMP()`,
		next, due.Monitor.ID, due.ClaimID)
}

// Only transitions need a transaction. The lease and previous status guard
// both the state write and its timeline event.
func (r *Repository) UpdateState(ctx context.Context, args UpdateStateArgs) error {
	const q = `
  UPDATE optikk.monitor_state
     SET status = ?, current_value = ?, last_evaluated_at = ?, next_evaluation_at = ?,
         triggered_at = ?, acked_at = IF(?, NULL, acked_at),
         acked_by_user_id = IF(?, NULL, acked_by_user_id),
         pending_json = IF(? OR acked_at IS NULL, ?, NULL),
         no_data_since = ?, evaluation_count = evaluation_count + 1,
         claimed_by = IF(?, claimed_by, NULL), claimed_until = IF(?, claimed_until, NULL)
   WHERE monitor_id = ? AND status = ? AND claimed_by = ? AND claimed_until > UTC_TIMESTAMP()
 `
	var db sqlx.ExecerContext = r.db
	var tx *sqlx.Tx
	if args.Event != nil {
		var err error
		tx, err = r.db.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		db = tx
	}
	recovered := args.NewStatus == models.StatusOK
	err := dbutil.ExecMatched(ctx, db, "evaluator.UpdateState", q,
		args.NewStatus, args.CurrentValue, args.LastEvaluatedAt, args.NextEvaluationAt,
		args.TriggeredAt, recovered, recovered, recovered,
		args.Pending, args.NoDataSince, args.Deliver, args.Deliver,
		args.MonitorID, args.PrevStatus, args.ClaimID)
	if err != nil || tx == nil {
		return err
	}
	e := args.Event
	_, err = dbutil.ExecSQL(ctx, tx, "evaluator.InsertEvent", `INSERT INTO optikk.monitor_events
 (monitor_id,tenant_id,kind,value,threshold,started_at,note) VALUES (?,?,?,?,?,?,?)`,
		e.MonitorID, e.TenantID, e.Kind, e.Value, e.Threshold, e.StartedAt, e.Note)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Check the live state immediately before each external send. A slow channel
// can leave enough time for the incident to be acknowledged or muted.
func (r *Repository) deliveryEnabled(ctx context.Context, due DueMonitor) (bool, error) {
	var active bool
	err := dbutil.GetSQL(ctx, r.db, "evaluator.deliveryEnabled", &active, `SELECT EXISTS(
   SELECT 1 FROM optikk.monitors m JOIN optikk.monitor_state s ON s.monitor_id=m.id
   WHERE m.id=? AND m.active AND (m.muted_until IS NULL OR m.muted_until<=UTC_TIMESTAMP())
   AND s.acked_at IS NULL AND s.claimed_by=? AND s.claimed_until>UTC_TIMESTAMP())`, due.Monitor.ID, due.ClaimID)
	return active, err
}

func (r *Repository) deliveryChannels(ctx context.Context, tenantID int64, ids []int64) ([]models.ChannelRow, error) {
	return channels.ByIDs(ctx, r.db, tenantID, ids)
}

// Persist each acknowledgement before attempting the next channel. A timeout
// without an acknowledgement leaves that channel pending for at-least-once delivery.
func (r *Repository) saveDelivery(ctx context.Context, due DueMonitor, pending sql.NullString, delivered, finished bool) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	return dbutil.ExecMatched(cleanup, r.db, "evaluator.saveDelivery", `UPDATE optikk.monitor_state
 SET pending_json=IF(acked_at IS NULL,?,NULL),last_notified_at=IF(?,UTC_TIMESTAMP(),last_notified_at),
 claimed_by=IF(?,NULL,claimed_by), claimed_until=IF(?,NULL,claimed_until)
 WHERE monitor_id=? AND claimed_by=? AND claimed_until>UTC_TIMESTAMP()`, pending, delivered, finished, finished, due.Monitor.ID, due.ClaimID)
}

func (r *Repository) MarkChannelDelivered(ctx context.Context, id int64, at time.Time, deliveryErr error) error {
	return channels.MarkDelivered(ctx, r.db, id, at, deliveryErr)
}
