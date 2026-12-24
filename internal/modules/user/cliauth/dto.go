package cliauth

import "time"

type AuthorizeRequest struct {
	RedirectURI         string `json:"redirectUri"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	DeviceName          string `json:"deviceName"`
}

type AuthorizeResponse struct {
	Code      string `json:"code"`
	ExpiresIn int    `json:"expiresIn"`
}

type TokenRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"codeVerifier"`
	RedirectURI  string `json:"redirectUri"`
}

type AuthCodeRecord struct {
	ID            int64      `db:"id"`
	CodeHash      string     `db:"code_hash"`
	UserID        int64      `db:"user_id"`
	CodeChallenge string     `db:"code_challenge"`
	RedirectURI   string     `db:"redirect_uri"`
	DeviceName    *string    `db:"device_name"`
	ConsumedAt    *time.Time `db:"consumed_at"`
	ExpiresAt     time.Time  `db:"expires_at"`
}
