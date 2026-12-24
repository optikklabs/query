package cliauth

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

func (r *Repository) InsertAuthCode(ctx context.Context, codeHash string, userID int64, codeChallenge, redirectURI, deviceName string, expiresAt time.Time) error {
	_, err := dbutil.ExecSQL(ctx, r.db, "user.InsertCLIAuthCode", `
		INSERT INTO cli_auth_codes (code_hash, user_id, code_challenge, redirect_uri, device_name, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, codeHash, userID, codeChallenge, redirectURI, shared.NullableTruncated(deviceName, 128), expiresAt)
	return err
}

func (r *Repository) FindAuthCode(ctx context.Context, codeHash string) (AuthCodeRecord, error) {
	var rec AuthCodeRecord
	err := dbutil.GetSQL(ctx, r.db, "user.FindCLIAuthCode", &rec, `
		SELECT id, code_hash, user_id, code_challenge, redirect_uri, device_name, consumed_at, expires_at
		FROM cli_auth_codes
		WHERE code_hash = ?
		LIMIT 1
	`, codeHash)
	return rec, err
}

func (r *Repository) ConsumeAuthCode(ctx context.Context, codeHash string, at time.Time) error {
	return dbutil.ExecMatched(ctx, r.db, "user.ConsumeCLIAuthCode", `
		UPDATE cli_auth_codes SET consumed_at = ? WHERE code_hash = ? AND consumed_at IS NULL
	`, at, codeHash)
}
