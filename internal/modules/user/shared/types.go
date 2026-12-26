package shared

import (
	"time"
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
	FamilyID   string     `db:"family_id" json:"familyId"`
	DeviceName *string    `db:"device_name" json:"deviceName,omitempty"`
	LastIP     *string    `db:"last_ip" json:"lastIp,omitempty"`
	LastUsedAt *time.Time `db:"last_used_at" json:"lastUsedAt,omitempty"`
	ExpiresAt  time.Time  `db:"expires_at" json:"expiresAt"`
	CreatedAt  time.Time  `db:"created_at" json:"createdAt"`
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
