package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/oklog/run"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	_ "google.golang.org/grpc/encoding/gzip" // register gzip compressor for gRPC
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	metav1 "github.com/optikklabs/proto/gen/go/optikk/query/meta/v1"
	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/infra/middleware"
	"github.com/optikklabs/query/internal/modules/llm"
	llm_insights "github.com/optikklabs/query/internal/modules/llm/insights"
	llm_overview "github.com/optikklabs/query/internal/modules/llm/overview"
	llm_scores "github.com/optikklabs/query/internal/modules/llm/scores"
	llm_traces "github.com/optikklabs/query/internal/modules/llm/traces"
	"github.com/optikklabs/query/internal/modules/saturation"
	saturation_database "github.com/optikklabs/query/internal/modules/saturation/database"
	saturation_kafka "github.com/optikklabs/query/internal/modules/saturation/kafka"
	kafka_explorer "github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	kafka_topology "github.com/optikklabs/query/internal/modules/saturation/kafka/topology"
	"github.com/optikklabs/query/internal/modules/services"
	services_redfleet "github.com/optikklabs/query/internal/modules/services/redfleet"
	services_topology "github.com/optikklabs/query/internal/modules/services/topology"
	"github.com/optikklabs/query/internal/modules/traces"
	traces_detail "github.com/optikklabs/query/internal/modules/traces/detail"
	traces_spandetail "github.com/optikklabs/query/internal/modules/traces/detail/spandetail"
	traces_tracedetail "github.com/optikklabs/query/internal/modules/traces/detail/tracedetail"
	traces_explorer "github.com/optikklabs/query/internal/modules/traces/explorer"
	"github.com/optikklabs/query/internal/modules/user"
	user_auth "github.com/optikklabs/query/internal/modules/user/auth"
	user_device "github.com/optikklabs/query/internal/modules/user/device"
	user_signup "github.com/optikklabs/query/internal/modules/user/signup"
)

type metaGRPCServer struct {
	metav1.UnimplementedMetaServiceServer
	cfg config.ServerConfig
}

func (s *metaGRPCServer) GetLatestCLIVersion(context.Context, *commonv1.Empty) (*metav1.CLIVersionResponse, error) {
	return &metav1.CLIVersionResponse{
		LatestVersion:       s.cfg.CLILatestVersion,
		MinSupportedVersion: s.cfg.CLIMinSupportedVersion,
		ReleaseUrl:          s.cfg.CLIReleaseURL,
	}, nil
}

type reloadableCert struct {
	certFile string
	keyFile  string

	mu      sync.RWMutex
	cert    *tls.Certificate
	certMod time.Time
	keyMod  time.Time
}

func newReloadableCert(certFile, keyFile string) (*reloadableCert, error) {
	rc := &reloadableCert{certFile: certFile, keyFile: keyFile}
	if _, err := rc.get(nil); err != nil {
		return nil, err
	}
	return rc, nil
}

func (rc *reloadableCert) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	certInfo, err := os.Stat(rc.certFile)
	if err != nil {
		return nil, err
	}
	keyInfo, err := os.Stat(rc.keyFile)
	if err != nil {
		return nil, err
	}

	rc.mu.RLock()
	if rc.cert != nil && certInfo.ModTime().Equal(rc.certMod) && keyInfo.ModTime().Equal(rc.keyMod) {
		cert := rc.cert
		rc.mu.RUnlock()
		return cert, nil
	}
	rc.mu.RUnlock()

	pair, err := tls.LoadX509KeyPair(rc.certFile, rc.keyFile)
	if err != nil {
		return nil, err
	}
	rc.mu.Lock()
	rc.cert = &pair
	rc.certMod = certInfo.ModTime()
	rc.keyMod = keyInfo.ModTime()
	rc.mu.Unlock()
	return &pair, nil
}

func buildGRPCTLSCredentials(cfg config.ServerConfig) (credentials.TransportCredentials, error) {
	rc, err := newReloadableCert(cfg.GRPCTLSCertFile, cfg.GRPCTLSKeyFile)
	if err != nil {
		return nil, fmt.Errorf("load gRPC TLS keypair: %w", err)
	}
	tlsCfg := &tls.Config{
		MinVersion:     tls.VersionTLS13,
		GetCertificate: rc.get,
		NextProtos:     []string{"h2"},
	}
	if cfg.GRPCTLSClientCAFile != "" {
		pem, err := os.ReadFile(cfg.GRPCTLSClientCAFile)
		if err != nil {
			return nil, fmt.Errorf("read gRPC client CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("gRPC client CA file contains no valid PEM certificates")
		}
		tlsCfg.ClientCAs = pool
		tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return credentials.NewTLS(tlsCfg), nil
}

func (a *App) NewGRPCServer(opts ...grpc.ServerOption) *grpc.Server {
	cfg := a.Config.Server
	limiter := a.Limiter
	if limiter == nil {
		limiter = middleware.NewTenantLimiter(100, 200)
	}
	baseOpts := []grpc.ServerOption{
		grpc.MaxConcurrentStreams(cfg.GRPCMaxConcurrentStreams),
		grpc.MaxRecvMsgSize(cfg.GRPCMaxRecvMsgSize),
		grpc.MaxSendMsgSize(cfg.GRPCMaxSendMsgSize),
		grpc.ConnectionTimeout(15 * time.Second),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    time.Duration(cfg.GRPCKeepaliveTimeSec) * time.Second,
			Timeout: time.Duration(cfg.GRPCKeepaliveTimeoutSec) * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.ChainUnaryInterceptor(
			middleware.GRPCRequestIDUnary(),
			middleware.GRPCRecoveryUnary(),
			middleware.GRPCClientIPUnary(),
			middleware.GRPCMetricsUnary(),
			middleware.GRPCAuthUnary(a.Infra.Tokens),
			middleware.GRPCRateLimitUnary(limiter),
		),
		grpc.ChainStreamInterceptor(
			middleware.GRPCRequestIDStream(),
			middleware.GRPCRecoveryStream(),
			middleware.GRPCClientIPStream(),
			middleware.GRPCMetricsStream(),
			middleware.GRPCAuthStream(a.Infra.Tokens),
			middleware.GRPCRateLimitStream(limiter, max(1, cfg.GRPCMaxStreamsPerTenant)),
		),
	}
	baseOpts = append(baseOpts, opts...)
	srv := grpc.NewServer(baseOpts...)

	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)

	metav1.RegisterMetaServiceServer(srv, &metaGRPCServer{cfg: cfg})

	for _, mod := range a.Modules {
		if gm, ok := mod.(GRPCModule); ok {
			gm.RegisterGRPC(srv)
		}
	}
	a.registerCompositeGRPC(srv)
	if cfg.GRPCReflectionEnabled {
		reflection.Register(srv)
	}
	return srv
}

func (a *App) registerCompositeGRPC(srv grpc.ServiceRegistrar) {
	var (
		authSvc     *user_auth.Service
		deviceSvc   *user_device.Service
		signupSvc   *user_signup.Service
		traceExpSvc *traces_explorer.Service
		traceDetSvc *traces_tracedetail.Service
		spanDetSvc  *traces_spandetail.Service
		redSvcs     services_redfleet.Services
		topoSvc     *services_topology.Service
		llmSvc      *llm_overview.Service
		llmInsSvc   *llm_insights.Service
		llmTrSvc    *llm_traces.Service
		llmScoreSvc *llm_scores.Service
		dbSvcs      saturation_database.Services
		kafkaExpSvc *kafka_explorer.Service
		kafkaTopSvc *kafka_topology.Service
		hasDB       bool
		hasRed      bool
	)
	for _, mod := range a.Modules {
		switch m := mod.(type) {
		case *user_auth.Module:
			authSvc = m.Service()
		case *user_device.Module:
			deviceSvc = m.Service()
		case *user_signup.Module:
			signupSvc = m.Service()
		case *traces_explorer.Module:
			traceExpSvc = m.Service()
		case *traces_detail.Module:
			traceDetSvc = m.TraceService()
			spanDetSvc = m.SpanService()
		case *services_redfleet.Module:
			redSvcs = m.Services()
			hasRed = true
		case *services_topology.Module:
			topoSvc = m.Service()
		case *llm_overview.Module:
			llmSvc = m.Service()
		case *llm_insights.Module:
			llmInsSvc = m.Service()
		case *llm_traces.Module:
			llmTrSvc = m.Service()
		case *llm_scores.Module:
			llmScoreSvc = m.Service()
		case *saturation_database.Module:
			dbSvcs = m.Services()
			hasDB = true
		case *saturation_kafka.Module:
			kafkaExpSvc = m.ExplorerService()
			kafkaTopSvc = m.TopologyService()
		}
	}

	if authSvc != nil && deviceSvc != nil && signupSvc != nil {
		user.RegisterGRPC(srv, authSvc, deviceSvc, signupSvc)
	}
	if traceExpSvc != nil && traceDetSvc != nil && spanDetSvc != nil {
		traces.RegisterGRPC(srv, traceExpSvc, traceDetSvc, spanDetSvc)
	}
	if hasRed && topoSvc != nil {
		services.RegisterGRPC(srv, redSvcs, topoSvc)
	}
	if llmSvc != nil && llmInsSvc != nil && llmTrSvc != nil && llmScoreSvc != nil {
		llm.RegisterGRPC(srv, llmSvc, llmInsSvc, llmTrSvc, llmScoreSvc)
	}
	if hasDB && kafkaExpSvc != nil && kafkaTopSvc != nil {
		saturation.RegisterGRPC(srv, dbSvcs, kafkaExpSvc, kafkaTopSvc)
	}
}

func (a *App) addGRPCServerActor(ctx context.Context, g *run.Group) error {
	port := a.Config.Server.GRPCPort
	if port == "" {
		return nil
	}
	var opts []grpc.ServerOption
	if a.Config.Server.GRPCTLSCertFile != "" {
		creds, err := buildGRPCTLSCredentials(a.Config.Server)
		if err != nil {
			return err
		}
		opts = append(opts, grpc.Creds(creds))
	} else {
		slog.WarnContext(ctx, "gRPC server starting without TLS (non-production only)", slog.String("port", port))
	}

	addr := ":" + port
	var lc net.ListenConfig
	lis, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("query: gRPC listen failed on %s: %w", addr, err)
	}

	srv := a.NewGRPCServer(opts...) //nolint:contextcheck // constructs server interceptors that derive context per RPC
	slog.InfoContext(ctx, "starting gRPC server", slog.String("addr", addr))
	g.Add(func() error {
		return srv.Serve(lis)
	}, func(error) {
		done := make(chan struct{})
		go func() {
			srv.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			srv.Stop()
		}
	})
	return nil
}
