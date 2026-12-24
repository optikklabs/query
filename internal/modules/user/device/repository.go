package device

import (
	"context"
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/user/shared"
)

type Repository struct {
	db *sqlx.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: sqlx.NewDb(db, "mysql")}
}

func (r *Repository) InsertDeviceCode(ctx context.Context, deviceCodeHash, userCode, deviceName, clientIP string, expiresAt time.Time) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.InsertDeviceCode", `
		INSERT INTO device_codes (device_code_hash, user_code, device_name, client_ip, expires_at)
		VALUES (?, ?, ?, ?, ?)
	`, deviceCodeHash, userCode, shared.NullableTruncated(deviceName, 128), shared.NullableTruncated(clientIP, 45), expiresAt)
	return err
}

func (r *Repository) FindDeviceCode(ctx context.Context, deviceCodeHash string) (shared.DeviceCodeRecord, error) {
	var d shared.DeviceCodeRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindDeviceCode", &d, `
		SELECT id, device_code_hash, user_code, user_id, device_name, client_ip, approved_at, denied_at, consumed_at, last_polled_at, expires_at, created_at
		FROM device_codes
		WHERE device_code_hash = ?
		LIMIT 1
	`, deviceCodeHash)
	return d, err
}

func (r *Repository) FindDeviceCodeByUserCode(ctx context.Context, userCode string) (shared.DeviceCodeRecord, error) {
	var d shared.DeviceCodeRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindDeviceCodeByUserCode", &d, `
		SELECT id, device_code_hash, user_code, user_id, device_name, client_ip, approved_at, denied_at, consumed_at, last_polled_at, expires_at, created_at
		FROM device_codes
		WHERE user_code = ?
		LIMIT 1
	`, userCode)
	return d, err
}

func (r *Repository) TouchDeviceCodePolled(ctx context.Context, deviceCodeHash string, at time.Time) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.TouchDeviceCodePolled", `
		UPDATE device_codes SET last_polled_at = ? WHERE device_code_hash = ?
	`, at, deviceCodeHash)
	return err
}

// DecideDeviceCode records approval or denial, returning sql.ErrNoRows when
// the code was already decided or consumed.
func (r *Repository) DecideDeviceCode(ctx context.Context, userCode string, userID int64, at time.Time, approve bool) error {
	if approve {
		return dbutil.ExecMatched(ctx, r.db, "user.ApproveDeviceCode", `
			UPDATE device_codes SET approved_at = ?, user_id = ?
			WHERE user_code = ? AND approved_at IS NULL AND denied_at IS NULL AND consumed_at IS NULL
		`, at, userID, userCode)
	}
	return dbutil.ExecMatched(ctx, r.db, "user.DenyDeviceCode", `
		UPDATE device_codes SET denied_at = ?, user_id = ?
		WHERE user_code = ? AND approved_at IS NULL AND denied_at IS NULL AND consumed_at IS NULL
	`, at, userID, userCode)
}

// ConsumeDeviceCode returns sql.ErrNoRows when the code was already consumed,
// so concurrent polls cannot both receive a session.
func (r *Repository) ConsumeDeviceCode(ctx context.Context, deviceCodeHash string, at time.Time) error {
	return dbutil.ExecMatched(ctx, r.db, "user.ConsumeDeviceCode", `
		UPDATE device_codes SET consumed_at = ? WHERE device_code_hash = ? AND consumed_at IS NULL
	`, at, deviceCodeHash)
}
