package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

type Config struct {
	Environment string           `yaml:"environment"`
	Server      ServerConfig     `yaml:"server"`
	MySQL       MySQLConfig      `yaml:"mysql"`
	ClickHouse  ClickHouseConfig `yaml:"clickhouse"`
	Auth        AuthConfig       `yaml:"auth"`
	Email       EmailConfig      `yaml:"email"`
	Ingestion   IngestionConfig  `yaml:"ingestion"`
	Billing     BillingConfig    `yaml:"billing"`
}

func Load(path ...string) (Config, error) {
	p := "config.yml"
	if len(path) > 0 && path[0] != "" {
		p = path[0]
	}

	resolved, err := resolveConfigFilePath(p)
	if err != nil {
		return Config{}, err
	}

	v := viper.New()
	v.SetConfigFile(resolved)

	setDefaults(v)

	v.SetEnvPrefix("OPTIKK")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("cannot read config file %s: %w", resolved, err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecoderConfigOption(func(dc *mapstructure.DecoderConfig) {
		dc.TagName = "yaml"
	})); err != nil {
		return Config{}, fmt.Errorf("invalid config in %s: %w", resolved, err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

const minJWTSecretLen = 32

// CookieSameSiteModes lists the accepted auth.cookie_same_site values.
var CookieSameSiteModes = []string{"lax", "strict", "none"}

func (c Config) Validate() error {
	if len(c.Auth.JWTSecret) < minJWTSecretLen {
		return fmt.Errorf("auth.jwt_secret must be at least %d bytes", minJWTSecretLen)
	}
	if c.Auth.AccessTTLMs <= 0 || c.Auth.RefreshTTLMs <= 0 || c.Auth.CLIRefreshTTLMs <= 0 {
		return errors.New("auth.access_ttl_ms, auth.refresh_ttl_ms, and auth.cli_refresh_ttl_ms must be positive")
	}
	appURL, err := url.Parse(strings.TrimSpace(c.Auth.AppBaseURL))
	if err != nil || (appURL.Scheme != "http" && appURL.Scheme != "https") || appURL.Host == "" {
		return errors.New("auth.app_base_url must be a valid http or https URL")
	}
	if !slices.Contains(CookieSameSiteModes, c.Auth.CookieSameSite) {
		return fmt.Errorf("auth.cookie_same_site must be one of %v", CookieSameSiteModes)
	}
	if c.Auth.CookieSameSite == "none" && !c.Auth.CookieSecure {
		return errors.New("auth.cookie_same_site none requires auth.cookie_secure")
	}
	if c.Server.Port == "" || c.Server.MetricsPort == "" {
		return errors.New("server.port and server.metrics_port must be set")
	}
	if c.Server.GRPCMaxRecvMsgSize <= 0 || c.Server.GRPCMaxSendMsgSize <= 0 || c.Server.GRPCMaxConcurrentStreams == 0 {
		return errors.New("server.grpc message size and concurrent stream limits must be positive")
	}
	if c.Server.GRPCKeepaliveTimeSec <= 0 || c.Server.GRPCKeepaliveTimeoutSec <= 0 {
		return errors.New("server.grpc keepalive durations must be positive")
	}
	if c.Server.GRPCMaxStreamsPerTenant <= 0 {
		return errors.New("server.grpc_max_streams_per_tenant must be positive")
	}
	hasCert := c.Server.GRPCTLSCertFile != ""
	hasKey := c.Server.GRPCTLSKeyFile != ""
	if hasCert != hasKey {
		return errors.New("server.grpc_tls_cert_file and server.grpc_tls_key_file must both be set or both empty")
	}
	if c.Server.GRPCTLSClientCAFile != "" && !hasCert {
		return errors.New("server.grpc_tls_client_ca_file requires server.grpc_tls_cert_file and server.grpc_tls_key_file")
	}
	if c.MySQL.Password == "" {
		return errors.New("mysql.password must not be empty")
	}
	if c.MySQL.MaxOpenConns <= 0 || c.MySQL.MaxIdleConns <= 0 {
		return errors.New("mysql.max_open_conns and mysql.max_idle_conns must be positive")
	}
	if c.ClickHouse.Password == "" {
		return errors.New("clickhouse.password must not be empty")
	}
	if c.ClickHouse.MaxOpenConns <= 0 || c.ClickHouse.MaxIdleConns <= 0 {
		return errors.New("clickhouse.max_open_conns and clickhouse.max_idle_conns must be positive")
	}
	if raw := strings.TrimSpace(c.Ingestion.InternalURL); raw != "" {
		ingestURL, err := url.Parse(raw)
		if err != nil || (ingestURL.Scheme != "http" && ingestURL.Scheme != "https") || ingestURL.Host == "" {
			return errors.New("ingestion.internal_url must be a valid http or https URL")
		}
	}
	if c.Environment == "production" {
		if !c.Auth.CookieSecure {
			return errors.New("auth.cookie_secure must be true in production")
		}
		if c.Server.AllowedOrigins == "" || strings.Contains(c.Server.AllowedOrigins, "localhost") || strings.Contains(c.Server.AllowedOrigins, "*") {
			return errors.New("server.allowed_origins must be an explicit non-local production allowlist")
		}
		if c.Email.ResendVerificationEnabled && (c.Email.ResendAPIKey == "" || c.Email.From == "" || c.Email.VerifyBaseURL == "") {
			return errors.New("email configuration must be set in production")
		}
		if c.Server.GRPCPort != "" {
			if c.Server.GRPCTLSCertFile == "" || c.Server.GRPCTLSKeyFile == "" || c.Server.GRPCTLSClientCAFile == "" {
				return errors.New("production gRPC requires TLS 1.3 mTLS (grpc_tls_cert_file, grpc_tls_key_file, grpc_tls_client_ca_file)")
			}
			if c.Server.GRPCReflectionEnabled {
				return errors.New("server.grpc_reflection_enabled must be false in production")
			}
		}
	}
	return nil
}

func resolveConfigFilePath(p string) (string, error) {
	if filepath.IsAbs(p) {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("config file %q: %w", p, err)
		}
		return p, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for dir := wd; ; {
		candidate := filepath.Join(dir, p)
		if st, statErr := os.Stat(candidate); statErr == nil && !st.IsDir() {
			return candidate, nil
		} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("config file %q: %w", candidate, statErr)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("config file %q not found (searched from %s upward)", p, wd)
		}
		dir = parent
	}
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("environment", "")

	v.SetDefault("server.port", "")
	v.SetDefault("server.metrics_port", "19091")
	v.SetDefault("server.allowed_origins", "")
	v.SetDefault("server.grpc_port", "19092")
	v.SetDefault("server.grpc_tls_cert_file", "")
	v.SetDefault("server.grpc_tls_key_file", "")
	v.SetDefault("server.grpc_tls_client_ca_file", "")
	v.SetDefault("server.grpc_max_concurrent_streams", 250)
	v.SetDefault("server.grpc_max_recv_msg_size", 4<<20)
	v.SetDefault("server.grpc_max_send_msg_size", 16<<20)
	v.SetDefault("server.grpc_keepalive_time_sec", 20)
	v.SetDefault("server.grpc_keepalive_timeout_sec", 10)
	v.SetDefault("server.grpc_max_streams_per_tenant", 16)
	v.SetDefault("server.grpc_reflection_enabled", false)
	v.SetDefault("server.cli_latest_version", "v2.0.0")
	v.SetDefault("server.cli_min_supported_version", "v2.0.0")
	v.SetDefault("server.cli_release_url", "https://github.com/optikklabs/optikk/releases")
	v.SetDefault("mysql.host", "")
	v.SetDefault("mysql.port", "")
	v.SetDefault("mysql.database", "")
	v.SetDefault("mysql.user", "")
	v.SetDefault("mysql.password", "")
	v.SetDefault("mysql.max_open_conns", 50)
	v.SetDefault("mysql.max_idle_conns", 25)

	v.SetDefault("clickhouse.host", "")
	v.SetDefault("clickhouse.port", "")
	v.SetDefault("clickhouse.database", "")
	v.SetDefault("clickhouse.user", "")
	v.SetDefault("clickhouse.password", "")
	v.SetDefault("clickhouse.max_open_conns", 12)
	v.SetDefault("clickhouse.max_idle_conns", 6)

	v.SetDefault("clickhouse.query_budgets.dashboard.max_execution_time", 10)
	v.SetDefault("clickhouse.query_budgets.dashboard.max_rows_to_read", 300_000_000)
	v.SetDefault("clickhouse.query_budgets.dashboard.max_memory_usage", 2*1024*1024*1024)
	v.SetDefault("clickhouse.query_budgets.dashboard.max_result_rows", 100_000)
	v.SetDefault("clickhouse.query_budgets.dashboard.max_threads", 4)
	v.SetDefault("clickhouse.query_budgets.dashboard.priority", 1)

	v.SetDefault("clickhouse.query_budgets.overview.max_execution_time", 30)
	v.SetDefault("clickhouse.query_budgets.overview.max_rows_to_read", 500_000_000)
	v.SetDefault("clickhouse.query_budgets.overview.max_memory_usage", 4*1024*1024*1024)
	v.SetDefault("clickhouse.query_budgets.overview.max_result_rows", 100_000)
	v.SetDefault("clickhouse.query_budgets.overview.max_threads", 4)
	v.SetDefault("clickhouse.query_budgets.overview.priority", 5)

	v.SetDefault("clickhouse.query_budgets.explorer.max_execution_time", 60)
	v.SetDefault("clickhouse.query_budgets.explorer.max_rows_to_read", 1_000_000_000)
	v.SetDefault("clickhouse.query_budgets.explorer.max_memory_usage", 4*1024*1024*1024)
	v.SetDefault("clickhouse.query_budgets.explorer.max_result_rows", 100_000)
	v.SetDefault("clickhouse.query_budgets.explorer.max_threads", 4)
	v.SetDefault("clickhouse.query_budgets.explorer.priority", 10)
	v.SetDefault("auth.jwt_secret", "")
	v.SetDefault("auth.access_ttl_ms", 900000)
	v.SetDefault("auth.refresh_ttl_ms", 604800000)
	v.SetDefault("auth.cli_refresh_ttl_ms", 2592000000)
	v.SetDefault("auth.app_base_url", "https://app.optikk.in")
	v.SetDefault("auth.refresh_cookie_name", "optikk_refresh")
	v.SetDefault("auth.cookie_domain", "")
	v.SetDefault("auth.cookie_secure", false)
	v.SetDefault("auth.cookie_same_site", "lax")
	v.SetDefault("email.resend_verification_enabled", true)
	v.SetDefault("email.resend_api_key", "")
	v.SetDefault("email.from", "")
	v.SetDefault("email.verify_base_url", "")

	v.SetDefault("ingestion.public_grpc_endpoint", "ingest.optikk.in:4317")
	v.SetDefault("ingestion.public_http_endpoint", "https://ingest.optikk.in:4318")
	v.SetDefault("ingestion.internal_url", "")
	v.SetDefault("ingestion.internal_token", "")

	v.SetDefault("billing.gb_price_usd", 0.10)
	v.SetDefault("billing.metric_million_samples_price_usd", 0.10)
	v.SetDefault("billing.monthly_record_commitment", 5_000_000_000)
	v.SetDefault("billing.monthly_byte_commitment", 50<<40) // 50 TiB
}
