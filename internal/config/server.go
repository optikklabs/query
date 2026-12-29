package config

import (
	"time"
)

type ServerConfig struct {
	Port                     string `yaml:"port"`
	MetricsPort              string `yaml:"metrics_port"`
	AllowedOrigins           string `yaml:"allowed_origins"`
	GRPCPort                 string `yaml:"grpc_port"`
	GRPCTLSCertFile          string `yaml:"grpc_tls_cert_file"`
	GRPCTLSKeyFile           string `yaml:"grpc_tls_key_file"`
	GRPCTLSClientCAFile      string `yaml:"grpc_tls_client_ca_file"`
	GRPCMaxConcurrentStreams uint32 `yaml:"grpc_max_concurrent_streams"`
	GRPCMaxRecvMsgSize       int    `yaml:"grpc_max_recv_msg_size"`
	GRPCMaxSendMsgSize       int    `yaml:"grpc_max_send_msg_size"`
	GRPCKeepaliveTimeSec     int    `yaml:"grpc_keepalive_time_sec"`
	GRPCKeepaliveTimeoutSec  int    `yaml:"grpc_keepalive_timeout_sec"`
	GRPCMaxStreamsPerTenant  int    `yaml:"grpc_max_streams_per_tenant"`
	GRPCReflectionEnabled    bool   `yaml:"grpc_reflection_enabled"`
	CLILatestVersion         string `yaml:"cli_latest_version"`
	CLIMinSupportedVersion   string `yaml:"cli_min_supported_version"`
	CLIReleaseURL            string `yaml:"cli_release_url"`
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
