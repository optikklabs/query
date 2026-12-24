package auth

import "time"

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AuthContextResponse
	AccessToken string `json:"accessToken"`
}

type CLISessionResponse struct {
	LoginResponse
	ExpiresIn        int    `json:"expiresIn"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	RefreshExpiresIn int    `json:"refreshExpiresIn,omitempty"`
}

type SessionMeta struct {
	DeviceName string
	ClientIP   string
}

type CLIRefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type CLIRevokeRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type AuthUserSummary struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type AuthTenantSummary struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Role          string     `json:"role"`
	AccountStatus string     `json:"accountStatus"`
	TrialEndsAt   *time.Time `json:"trialEndsAt,omitempty"`
}

type AuthContextResponse struct {
	User   AuthUserSummary   `json:"user"`
	Tenant AuthTenantSummary `json:"tenant"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

type ResetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type CLIAuthorizeRequest struct {
	RedirectURI         string `json:"redirectUri"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	DeviceName          string `json:"deviceName"`
}

type CLIAuthorizeResponse struct {
	Code      string `json:"code"`
	ExpiresIn int    `json:"expiresIn"`
}

type CLITokenRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"codeVerifier"`
	RedirectURI  string `json:"redirectUri"`
}

type CLIAuthCodeRecord struct {
	ID            int64      `db:"id"`
	CodeHash      string     `db:"code_hash"`
	UserID        int64      `db:"user_id"`
	CodeChallenge string     `db:"code_challenge"`
	RedirectURI   string     `db:"redirect_uri"`
	DeviceName    *string    `db:"device_name"`
	ConsumedAt    *time.Time `db:"consumed_at"`
	ExpiresAt     time.Time  `db:"expires_at"`
}
