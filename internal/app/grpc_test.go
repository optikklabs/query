package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	accountv1 "github.com/optikklabs/proto/gen/go/optikk/query/account/v1"
	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	metav1 "github.com/optikklabs/proto/gen/go/optikk/query/meta/v1"
	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/infra/middleware"
	"github.com/optikklabs/query/internal/infra/token"
	user_tenant "github.com/optikklabs/query/internal/modules/user/tenant"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

func testAppConfig() config.Config {
	return config.Config{
		Environment: "development",
		Server: config.ServerConfig{
			Port:                     "19090",
			MetricsPort:              "19091",
			GRPCPort:                 "19092",
			GRPCMaxConcurrentStreams: 250,
			GRPCMaxRecvMsgSize:       4 << 20,
			GRPCMaxSendMsgSize:       16 << 20,
			GRPCKeepaliveTimeSec:     20,
			GRPCKeepaliveTimeoutSec:  10,
			GRPCMaxStreamsPerTenant:  4,
			CLILatestVersion:         "v2.0.0",
			CLIMinSupportedVersion:   "v2.0.0",
			CLIReleaseURL:            "https://github.com/optikklabs/optikk/releases",
		},
		Auth: config.AuthConfig{
			JWTSecret:         "test-secret-key-must-be-at-least-32-bytes-long",
			AccessTTLMs:       900_000,
			RefreshTTLMs:      604_800_000,
			CLIRefreshTTLMs:   2_592_000_000,
			AppBaseURL:        "https://app.optikk.in",
			RefreshCookieName: "optikk_refresh",
			CookieSameSite:    "lax",
		},
		MySQL:      config.MySQLConfig{Password: "pw", MaxOpenConns: 5, MaxIdleConns: 2},
		ClickHouse: config.ClickHouseConfig{Password: "pw", MaxOpenConns: 5, MaxIdleConns: 2},
	}
}

func startBufconnServer(t *testing.T, a *App) (*grpc.ClientConn, func()) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := a.NewGRPCServer()
	go func() { _ = srv.Serve(lis) }()
	conn, err := grpc.NewClient(
		"passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		srv.Stop()
		t.Fatalf("grpc.NewClient: %v", err)
	}
	return conn, func() {
		_ = conn.Close()
		srv.Stop()
		_ = lis.Close()
	}
}

func errorReason(t *testing.T, err error) string {
	t.Helper()
	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.Reason
		}
	}
	return ""
}

func TestGRPCHealthMetaAndAuth(t *testing.T) {
	cfg := testAppConfig()
	tokens := token.NewService(cfg)
	tenantMod := user_tenant.NewModule(user_tenant.NewService(nil, config.IngestionConfig{
		PublicGRPCEndpoint: "ingest.optikk.in:4317",
		PublicHTTPEndpoint: "https://ingest.optikk.in:4318",
	}))
	a := &App{
		Config:  cfg,
		Infra:   &Infra{Config: cfg, Tokens: tokens},
		Modules: []Module{tenantMod},
		Limiter: middleware.NewTenantLimiter(100, 200),
	}
	conn, cleanup := startBufconnServer(t, a)
	defer cleanup()

	healthResp, err := healthpb.NewHealthClient(conn).Check(t.Context(), &healthpb.HealthCheckRequest{})
	if err != nil || healthResp.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("health check = (%v, %v), want SERVING", healthResp, err)
	}

	metaResp, err := metav1.NewMetaServiceClient(conn).GetLatestCLIVersion(t.Context(), &commonv1.Empty{})
	if err != nil || metaResp.LatestVersion != "v2.0.0" {
		t.Fatalf("GetLatestCLIVersion = (%v, %v), want v2.0.0", metaResp, err)
	}

	acct := accountv1.NewAccountServiceClient(conn)
	_, err = acct.GetIngestionEndpoints(t.Context(), &commonv1.Empty{})
	if status.Code(err) != codes.Unauthenticated || errorReason(t, err) != errorcode.Unauthorized {
		t.Fatalf("unauthenticated call err = %v (reason %q)", err, errorReason(t, err))
	}

	jwtToken, err := tokens.SignAccess(token.AuthState{
		UserID: 7, Email: "dev@optikk.in", Role: "admin", DefaultTenantID: 1, TenantIDs: []int64{1},
	})
	if err != nil {
		t.Fatal(err)
	}

	authCtx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+jwtToken)
	ep, err := acct.GetIngestionEndpoints(authCtx, &commonv1.Empty{})
	if err != nil || ep.Grpc != "ingest.optikk.in:4317" {
		t.Fatalf("authenticated call = (%v, %v)", ep, err)
	}

	badTenantCtx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+jwtToken, "x-tenant-id", "99")
	_, err = acct.GetIngestionEndpoints(badTenantCtx, &commonv1.Empty{})
	if status.Code(err) != codes.PermissionDenied || errorReason(t, err) != errorcode.ForbiddenTenant {
		t.Fatalf("foreign tenant err = %v (reason %q)", err, errorReason(t, err))
	}
}

func TestSharedHTTPAndGRPCRateLimiter(t *testing.T) {
	cfg := testAppConfig()
	tokens := token.NewService(cfg)
	tenantMod := user_tenant.NewModule(user_tenant.NewService(nil, config.IngestionConfig{}))
	a := &App{
		Config:  cfg,
		Infra:   &Infra{Config: cfg, Tokens: tokens},
		Modules: []Module{tenantMod},
		Limiter: middleware.NewTenantLimiter(0.01, 1),
	}
	conn, cleanup := startBufconnServer(t, a)
	defer cleanup()

	jwtToken, err := tokens.SignAccess(token.AuthState{
		UserID: 1, Email: "a@b.c", Role: "admin", DefaultTenantID: 42, TenantIDs: []int64{42},
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/current/ingestion-endpoints", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec := httptest.NewRecorder()
	a.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("first HTTP call status = %d, want 200", rec.Code)
	}

	authCtx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+jwtToken)
	_, err = accountv1.NewAccountServiceClient(conn).GetIngestionEndpoints(authCtx, &commonv1.Empty{})
	if status.Code(err) != codes.ResourceExhausted || errorReason(t, err) != errorcode.RateLimited {
		t.Fatalf("second call over gRPC should share HTTP quota, got %v (reason %q)", err, errorReason(t, err))
	}
}

func TestProductionGRPCConfigValidation(t *testing.T) {
	cfg := testAppConfig()
	cfg.Environment = "production"
	cfg.Server.AllowedOrigins = "https://app.optikk.in"
	cfg.Auth.CookieSecure = true
	cfg.Email = config.EmailConfig{ResendVerificationEnabled: false}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected production config without mTLS certs to fail validation")
	}

	cfg.Server.GRPCTLSCertFile = "/cert.pem"
	cfg.Server.GRPCTLSKeyFile = "/key.pem"
	cfg.Server.GRPCTLSClientCAFile = "/ca.pem"
	cfg.Server.GRPCReflectionEnabled = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected production config with reflection enabled to fail validation")
	}

	cfg.Server.GRPCReflectionEnabled = false
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
}

func TestGRPCMTLS13Enforcement(t *testing.T) {
	dir := t.TempDir()
	caCert, caKey := generateCA(t)
	caFile := writePEM(t, dir, "ca.pem", "CERTIFICATE", caCert.Raw)
	srvCert, srvKey := generateSignedCert(t, caCert, caKey, "localhost", true)
	srvCertFile := writePEM(t, dir, "srv.pem", "CERTIFICATE", srvCert.Raw)
	srvKeyFile := writeKeyPEM(t, dir, "srv.key", srvKey)
	cliCert, cliKey := generateSignedCert(t, caCert, caKey, "traefik-edge", false)

	cfg := testAppConfig()
	cfg.Server.GRPCTLSCertFile = srvCertFile
	cfg.Server.GRPCTLSKeyFile = srvKeyFile
	cfg.Server.GRPCTLSClientCAFile = caFile

	srvCreds, err := buildGRPCTLSCredentials(cfg.Server)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Config: cfg, Infra: &Infra{Config: cfg, Tokens: token.NewService(cfg)}, Limiter: middleware.NewTenantLimiter(100, 200)}
	srv := a.NewGRPCServer(grpc.Creds(srvCreds))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	caPool := x509.NewCertPool()
	caPool.AddCert(caCert)

	// Valid TLS 1.3 mTLS succeeds.
	goodCreds := credentials.NewTLS(&tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      caPool,
		Certificates: []tls.Certificate{{Certificate: [][]byte{cliCert.Raw}, PrivateKey: cliKey}},
	})
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(goodCreds))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("mTLS TLS 1.3 health check failed: %v", err)
	}

	// Missing client cert fails.
	noClientCreds := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS13, RootCAs: caPool})
	badConn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(noClientCreds))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = badConn.Close() }()
	ctx2, cancel2 := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel2()
	if _, err := healthpb.NewHealthClient(badConn).Check(ctx2, &healthpb.HealthCheckRequest{}); err == nil {
		t.Fatal("expected missing client cert to be rejected")
	}

	// TLS 1.2 max fails against TLS 1.3 floor.
	tls12Creds := credentials.NewTLS(&tls.Config{
		MinVersion:   tls.VersionTLS12,
		MaxVersion:   tls.VersionTLS12,
		RootCAs:      caPool,
		Certificates: []tls.Certificate{{Certificate: [][]byte{cliCert.Raw}, PrivateKey: cliKey}},
	})
	conn12, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(tls12Creds))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn12.Close() }()
	ctx3, cancel3 := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel3()
	if _, err := healthpb.NewHealthClient(conn12).Check(ctx3, &healthpb.HealthCheckRequest{}); err == nil {
		t.Fatal("expected TLS 1.2 client to be rejected")
	}
}

func generateCA(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "optikk-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func generateSignedCert(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, cn string, isServer bool) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	if isServer {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		tmpl.DNSNames = []string{"localhost"}
	} else {
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func writePEM(t *testing.T, dir, name, typ string, der []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeKeyPEM(t *testing.T, dir, name string, key *ecdsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return writePEM(t, dir, name, "EC PRIVATE KEY", der)
}
