package auth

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

func (r *Repository) FindActiveUserByEmail(ctx context.Context, email string) (shared.AuthUser, error) {
	var u shared.AuthUser
	err := dbutil.GetSQL(ctx, r.db, "user.FindActiveUserByEmail", &u, `
		SELECT id, email, password_hash, name, tenant_id, role
		FROM users
		WHERE email = ? AND active = 1
		LIMIT 1
	`, email)
	return u, err
}

func (r *Repository) FindAuthUserByID(ctx context.Context, userID int64) (shared.AuthUser, error) {
	var u shared.AuthUser
	err := dbutil.GetSQL(ctx, r.db, "user.FindAuthUserByID", &u, `
		SELECT id, email, password_hash, name, tenant_id, role
		FROM users
		WHERE id = ? AND active = 1
		LIMIT 1
	`, userID)
	return u, err
}

func (r *Repository) UpdatePasswordAndRevokeSessions(ctx context.Context, userID int64, passwordHash string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = COALESCE(revoked_at, ?), revoked_reason = ?
		WHERE user_id = ? AND (revoked_at IS NULL OR revoked_reason = ?)
	`, time.Now().UTC(), shared.RevokedReasonRevoked, userID, shared.RevokedReasonRotated); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) InsertRefreshToken(ctx context.Context, userID int64, familyID, tokenHash, clientType string, meta SessionMeta, expiresAt time.Time) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.InsertRefreshToken", `
		INSERT INTO refresh_tokens (user_id, family_id, token_hash, client_type, device_name, last_ip, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, userID, familyID, tokenHash, clientType, shared.NullableTruncated(meta.DeviceName, 128), shared.NullableTruncated(meta.ClientIP, 45), expiresAt)
	return err
}

func (r *Repository) FindRefreshTokenByHash(ctx context.Context, tokenHash string) (shared.RefreshTokenRecord, error) {
	var t shared.RefreshTokenRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindRefreshTokenByHash", &t, `
		SELECT id, user_id, family_id, token_hash, client_type, device_name, last_ip, last_used_at, expires_at, revoked_at, revoked_reason, created_at
		FROM refresh_tokens
		WHERE token_hash = ?
		LIMIT 1
	`, tokenHash)
	return t, err
}

// RotateRefreshToken atomically revokes the presented token and stores its
// replacement within the same family.
// It reports false, storing nothing, when a concurrent rotation already
// revoked the token.
func (r *Repository) RotateRefreshToken(ctx context.Context, oldHash string, userID int64, familyID, newHash, clientType string, meta SessionMeta, expiresAt time.Time) (bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx, `
		UPDATE refresh_tokens SET revoked_at = ?, revoked_reason = ?, last_used_at = ?, last_ip = ? WHERE token_hash = ? AND revoked_at IS NULL
	`, now, shared.RevokedReasonRotated, now, shared.NullableTruncated(meta.ClientIP, 45), oldHash)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refresh_tokens (user_id, family_id, token_hash, client_type, device_name, last_ip, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, userID, familyID, newHash, clientType, shared.NullableTruncated(meta.DeviceName, 128), shared.NullableTruncated(meta.ClientIP, 45), now, expiresAt); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

const (
	// Keep original revocation timestamps; upgrade rotated rows so no sibling survives revocation.
	revokeSetSQL   = `revoked_at = COALESCE(revoked_at, ?), revoked_reason = ?`
	revokeWhereSQL = `(revoked_at IS NULL OR revoked_reason = ?)`
)

// RevokeFamily revokes every refresh token in a rotation family.
func (r *Repository) RevokeFamily(ctx context.Context, familyID string) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.RevokeRefreshFamily",
		`UPDATE refresh_tokens SET `+revokeSetSQL+` WHERE family_id = ? AND `+revokeWhereSQL,
		time.Now().UTC(), shared.RevokedReasonRevoked, familyID, shared.RevokedReasonRotated)
	return err
}

// RevokeCLIFamilyByToken revokes the family of a CLI refresh token.
func (r *Repository) RevokeCLIFamilyByToken(ctx context.Context, tokenHash string) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.RevokeCLIFamilyByToken", `
		UPDATE refresh_tokens rt
		JOIN (SELECT family_id FROM refresh_tokens WHERE token_hash = ? AND client_type = ? LIMIT 1) target
		  ON target.family_id = rt.family_id
		SET rt.revoked_at = COALESCE(rt.revoked_at, ?), rt.revoked_reason = ?
		WHERE rt.revoked_at IS NULL OR rt.revoked_reason = ?`,
		tokenHash, shared.ClientTypeCLI, time.Now().UTC(), shared.RevokedReasonRevoked, shared.RevokedReasonRotated)
	return err
}

func (r *Repository) ListCLISessions(ctx context.Context, userID int64) ([]shared.CLISessionSummary, error) {
	sessions := []shared.CLISessionSummary{}
	err := dbutil.SelectSQL(ctx, r.db, "user.ListCLISessions", &sessions, `
		SELECT family_id, device_name, last_ip, last_used_at, expires_at, created_at
		FROM refresh_tokens
		WHERE user_id = ? AND client_type = ? AND revoked_at IS NULL AND expires_at > ?
		ORDER BY COALESCE(last_used_at, created_at) DESC
	`, userID, shared.ClientTypeCLI, time.Now().UTC())
	return sessions, err
}

func (r *Repository) RevokeCLISession(ctx context.Context, userID int64, familyID string) error {
	return dbutil.ExecMatched(ctx, r.db, "user.RevokeCLISession",
		`UPDATE refresh_tokens SET `+revokeSetSQL+` WHERE user_id = ? AND family_id = ? AND client_type = ? AND `+revokeWhereSQL,
		time.Now().UTC(), shared.RevokedReasonRevoked, userID, familyID, shared.ClientTypeCLI, shared.RevokedReasonRotated)
}

func (r *Repository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.RevokeRefreshToken", `
		UPDATE refresh_tokens rt
		JOIN (SELECT family_id FROM refresh_tokens WHERE token_hash = ? LIMIT 1) target
		  ON target.family_id = rt.family_id
		SET rt.revoked_at = COALESCE(rt.revoked_at, ?), rt.revoked_reason = ?
		WHERE rt.revoked_at IS NULL OR rt.revoked_reason = ?`,
		tokenHash, time.Now().UTC(), shared.RevokedReasonRevoked, shared.RevokedReasonRotated)
	return err
}

func (r *Repository) FindTenantByID(ctx context.Context, tenantID int64) (shared.TenantRecord, error) {
	var t shared.TenantRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindTenantByID", &t, `
		SELECT id, name, active, api_key_prefix, account_status, trial_ends_at, created_at
		FROM tenant
		WHERE id = ?
		LIMIT 1
	`, tenantID)
	return t, err
}

func (r *Repository) InsertCLIAuthCode(ctx context.Context, codeHash string, userID int64, codeChallenge, redirectURI, deviceName string, expiresAt time.Time) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.InsertCLIAuthCode", `
		INSERT INTO cli_auth_codes (code_hash, user_id, code_challenge, redirect_uri, device_name, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, codeHash, userID, codeChallenge, redirectURI, shared.NullableTruncated(deviceName, 128), expiresAt)
	return err
}

func (r *Repository) FindCLIAuthCode(ctx context.Context, codeHash string) (CLIAuthCodeRecord, error) {
	var rec CLIAuthCodeRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindCLIAuthCode", &rec, `
		SELECT id, code_hash, user_id, code_challenge, redirect_uri, device_name, consumed_at, expires_at
		FROM cli_auth_codes
		WHERE code_hash = ?
		LIMIT 1
	`, codeHash)
	return rec, err
}

func (r *Repository) ConsumeCLIAuthCode(ctx context.Context, codeHash string, at time.Time) error {
	return dbutil.ExecMatched(ctx, r.db, "user.ConsumeCLIAuthCode", `
		UPDATE cli_auth_codes SET consumed_at = ? WHERE code_hash = ? AND consumed_at IS NULL
	`, at, codeHash)
}
