package config

import (
	"time"
)

type ServerConfig struct {
	Port           string `yaml:"port"`
	MetricsPort    string `yaml:"metrics_port"`
	AllowedOrigins string `yaml:"allowed_origins"`
}

type AuthConfig struct {
	JWTSecret         string `yaml:"jwt_secret"`
	AccessTTLMs       int64  `yaml:"access_ttl_ms"`
	RefreshTTLMs      int64  `yaml:"refresh_ttl_ms"`
	CLIRefreshTTLMs   int64  `yaml:"cli_refresh_ttl_ms"`
	AppBaseURL        string `yaml:"app_base_url"`
	RefreshCookieName string `yaml:"refresh_cookie_name"`
	CookieDomain      string `yaml:"cookie_domain"`
	CookieSecure      bool   `yaml:"cookie_secure"`
	CookieSameSite    string `yaml:"cookie_same_site"`
}

type LLMConfig struct {
	KeyEncryptionKey string `yaml:"key_encryption_key"`
}

// Billing rates and commitments used for usage-cost estimation.
type BillingConfig struct {
	GBPriceUSD                   float64 `yaml:"gb_price_usd"`
	MetricMillionSamplesPriceUSD float64 `yaml:"metric_million_samples_price_usd"`
	MonthlyRecordCommitment      uint64  `yaml:"monthly_record_commitment"`
	MonthlyByteCommitment        uint64  `yaml:"monthly_byte_commitment"`
}

// Public OTLP endpoints advertised to users for sending telemetry.
type IngestionConfig struct {
	PublicGRPCEndpoint string `yaml:"public_grpc_endpoint"`
	PublicHTTPEndpoint string `yaml:"public_http_endpoint"`
	InternalURL        string `yaml:"internal_url"`
	InternalToken      string `yaml:"internal_token"`
}

type EmailConfig struct {
	ResendVerificationEnabled bool   `yaml:"resend_verification_enabled"`
	ResendAPIKey              string `yaml:"resend_api_key"`
	From                      string `yaml:"from"`
	VerifyBaseURL             string `yaml:"verify_base_url"`
}

func (c Config) AccessTokenTTL() time.Duration {
	return time.Duration(c.Auth.AccessTTLMs) * time.Millisecond
}

func (c Config) RefreshTokenTTL() time.Duration {
	return time.Duration(c.Auth.RefreshTTLMs) * time.Millisecond
}

func (c Config) CLIRefreshTokenTTL() time.Duration {
	return time.Duration(c.Auth.CLIRefreshTTLMs) * time.Millisecond
}
