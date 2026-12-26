package shared

import (
	"encoding/json"
	"time"

	"github.com/optikklabs/query/internal/shared/nullable"
)

const (
	RoleAdmin            = "admin"
	RoleMember           = "member"
	ClientTypeWeb        = "web"
	ClientTypeCLI        = "cli"
	RevokedReasonRotated = "rotated"
	RevokedReasonRevoked = "revoked"
)

func IsValidRole(role string) bool {
	return role == RoleAdmin || role == RoleMember
}

type AuthUser struct {
	ID           int64   `db:"id"`
	Email        string  `db:"email"`
	PasswordHash *string `db:"password_hash"`
	Name         string  `db:"name"`
	TenantID     int64   `db:"tenant_id"`
	Role         string  `db:"role"`
}

type UserRecord struct {
	ID        int64     `db:"id"`
	Email     string    `db:"email"`
	Name      string    `db:"name"`
	TenantID  int64     `db:"tenant_id"`
	Active    bool      `db:"active"`
	Role      string    `db:"role"`
	CreatedAt time.Time `db:"created_at"`
}

type RefreshTokenRecord struct {
	ID            int64      `db:"id"`
	UserID        int64      `db:"user_id"`
	FamilyID      string     `db:"family_id"`
	TokenHash     string     `db:"token_hash"`
	ClientType    string     `db:"client_type"`
	DeviceName    *string    `db:"device_name"`
	LastIP        *string    `db:"last_ip"`
	LastUsedAt    *time.Time `db:"last_used_at"`
	ExpiresAt     time.Time  `db:"expires_at"`
	RevokedAt     *time.Time `db:"revoked_at"`
	RevokedReason *string    `db:"revoked_reason"`
	CreatedAt     time.Time  `db:"created_at"`
}

type CLISessionSummary struct {
	FamilyID   string     `db:"family_id"`
	DeviceName *string    `db:"device_name"`
	LastIP     *string    `db:"last_ip"`
	LastUsedAt *time.Time `db:"last_used_at"`
	ExpiresAt  time.Time  `db:"expires_at"`
	CreatedAt  time.Time  `db:"created_at"`
}

func (s CLISessionSummary) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		FamilyID     string  `json:"familyId"`
		DeviceName   *string `json:"deviceName"`
		LastIP       *string `json:"lastIp"`
		LastUsedAtMs *int64  `json:"lastUsedAtMs"`
		ExpiresAtMs  int64   `json:"expiresAtMs"`
		CreatedAtMs  int64   `json:"createdAtMs"`
	}{
		FamilyID:     s.FamilyID,
		DeviceName:   s.DeviceName,
		LastIP:       s.LastIP,
		LastUsedAtMs: nullable.TimePtrMs(s.LastUsedAt),
		ExpiresAtMs:  s.ExpiresAt.UnixMilli(),
		CreatedAtMs:  s.CreatedAt.UnixMilli(),
	})
}

type DeviceCodeRecord struct {
	ID             int64      `db:"id"`
	DeviceCodeHash string     `db:"device_code_hash"`
	UserCode       string     `db:"user_code"`
	UserID         *int64     `db:"user_id"`
	DeviceName     *string    `db:"device_name"`
	ClientIP       *string    `db:"client_ip"`
	ApprovedAt     *time.Time `db:"approved_at"`
	DeniedAt       *time.Time `db:"denied_at"`
	ConsumedAt     *time.Time `db:"consumed_at"`
	LastPolledAt   *time.Time `db:"last_polled_at"`
	ExpiresAt      time.Time  `db:"expires_at"`
	CreatedAt      time.Time  `db:"created_at"`
}

type TenantRecord struct {
	ID            int64      `db:"id"`
	Name          string     `db:"name"`
	Active        bool       `db:"active"`
	APIKeyPrefix  string     `db:"api_key_prefix"`
	AccountStatus string     `db:"account_status"`
	TrialEndsAt   *time.Time `db:"trial_ends_at"`
	CreatedAt     time.Time  `db:"created_at"`
}

type MessageResponse struct {
	Message string `json:"message"`
}
