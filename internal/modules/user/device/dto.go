package device

import (
	"time"

	"github.com/optikklabs/query/internal/modules/user/auth"
)

type DeviceCodeRequest struct {
	DeviceName string `json:"deviceName"`
}

type DeviceCodeResponse struct {
	DeviceCode              string `json:"deviceCode"`
	UserCode                string `json:"userCode"`
	VerificationURI         string `json:"verificationUri"`
	VerificationURIComplete string `json:"verificationUriComplete"`
	Interval                int    `json:"interval"`
	ExpiresIn               int    `json:"expiresIn"`
}

type DeviceTokenRequest struct {
	DeviceCode string `json:"deviceCode"`
}

type DeviceTokenResponse struct {
	Status  string                   `json:"status"`
	Session *auth.CLISessionResponse `json:"session,omitempty"`
}

type DeviceApproveRequest struct {
	UserCode string `json:"userCode"`
}

type DeviceLookupResponse struct {
	UserCode   string    `json:"userCode"`
	DeviceName *string   `json:"deviceName,omitempty"`
	ClientIP   *string   `json:"clientIp,omitempty"`
	ExpiresAt  time.Time `json:"expiresAt"`
}
