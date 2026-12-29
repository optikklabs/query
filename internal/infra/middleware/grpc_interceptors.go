package middleware

import (
	"context"
	"log/slog"
	"net"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/metrics"
	"github.com/optikklabs/query/internal/infra/token"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type clientIPKey struct{}

var publicGRPCMethods = map[string]struct{}{
	"/grpc.health.v1.Health/Check":                          {},
	"/optikk.query.meta.v1.MetaService/GetLatestCLIVersion": {},
	"/optikk.query.auth.v1.AuthService/Signup":              {},
	"/optikk.query.auth.v1.AuthService/VerifyEmail":         {},
	"/optikk.query.auth.v1.AuthService/ForgotPassword":      {},
	"/optikk.query.auth.v1.AuthService/ResetPassword":       {},
	"/optikk.query.auth.v1.AuthService/RefreshCLIToken":     {},
	"/optikk.query.auth.v1.AuthService/RevokeCLIToken":      {},
	"/optikk.query.auth.v1.AuthService/StartDeviceAuth":     {},
	"/optikk.query.auth.v1.AuthService/PollDeviceToken":     {},
	"/optikk.query.auth.v1.AuthService/WatchDeviceAuth":     {},
}

func IsPublicGRPCMethod(fullMethod string) bool {
	_, ok := publicGRPCMethods[fullMethod]
	return ok
}

func GRPCClientIP(ctx context.Context) string {
	if ip, ok := ctx.Value(clientIPKey{}).(string); ok && ip != "" {
		return ip
	}
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		host, _, err := net.SplitHostPort(p.Addr.String())
		if err == nil {
			return host
		}
		return p.Addr.String()
	}
	return ""
}

func grpcRequestIDFromIncoming(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	if vals := md.Get("x-request-id"); len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
		return strings.TrimSpace(vals[0])
	}
	if vals := md.Get("traceparent"); len(vals) > 0 {
		if id := traceIDFromTraceparent(vals[0]); id != "" {
			return id
		}
	}
	return newRequestID()
}

func grpcTrustedClientIP(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	if vals := md.Get("x-forwarded-for"); len(vals) > 0 {
		joined := strings.Join(vals, ",")
		parts := strings.Split(joined, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			if ip := strings.TrimSpace(parts[i]); ip != "" {
				return ip
			}
		}
	}
	return GRPCClientIP(ctx)
}

type wrappedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedStream) Context() context.Context { return w.ctx }

func GRPCRequestIDUnary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		id := grpcRequestIDFromIncoming(ctx)
		_ = grpc.SetHeader(ctx, metadata.Pairs("x-request-id", id))
		ctx = context.WithValue(ctx, requestIDKey, id)
		ctx = grpcerr.WithRequestID(ctx, id)
		return handler(ctx, req)
	}
}

func GRPCRequestIDStream() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx := ss.Context()
		id := grpcRequestIDFromIncoming(ctx)
		_ = ss.SetHeader(metadata.Pairs("x-request-id", id))
		ctx = context.WithValue(ctx, requestIDKey, id)
		ctx = grpcerr.WithRequestID(ctx, id)
		return handler(srv, &wrappedStream{ServerStream: ss, ctx: ctx})
	}
}

func GRPCRecoveryUnary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(ctx, "grpc panic recovered",
					slog.Any("error", recovered),
					slog.String("method", info.FullMethod),
					slog.String("ip", GRPCClientIP(ctx)),
					slog.String("request_id", grpcerr.RequestIDFrom(ctx)),
					slog.String("stack", string(debug.Stack())),
				)
				err = grpcerr.Status(ctx, codes.Internal, errorcode.Internal, "An unexpected error occurred")
			}
		}()
		return handler(ctx, req)
	}
}

func GRPCRecoveryStream() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		ctx := ss.Context()
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(ctx, "grpc stream panic recovered",
					slog.Any("error", recovered),
					slog.String("method", info.FullMethod),
					slog.String("ip", GRPCClientIP(ctx)),
					slog.String("request_id", grpcerr.RequestIDFrom(ctx)),
					slog.String("stack", string(debug.Stack())),
				)
				err = grpcerr.Status(ctx, codes.Internal, errorcode.Internal, "An unexpected error occurred")
			}
		}()
		return handler(srv, ss)
	}
}

func GRPCClientIPUnary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		return handler(context.WithValue(ctx, clientIPKey{}, grpcTrustedClientIP(ctx)), req)
	}
}

func GRPCClientIPStream() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx := context.WithValue(ss.Context(), clientIPKey{}, grpcTrustedClientIP(ss.Context()))
		return handler(srv, &wrappedStream{ServerStream: ss, ctx: ctx})
	}
}

func observeGRPC(fullMethod string, fn func() error) error {
	metrics.GRPCStarted.WithLabelValues(fullMethod).Inc()
	metrics.GRPCInFlight.WithLabelValues(fullMethod).Inc()
	defer metrics.GRPCInFlight.WithLabelValues(fullMethod).Dec()
	start := time.Now()
	err := fn()
	metrics.GRPCHandled.WithLabelValues(fullMethod, status.Code(err).String()).Inc()
	metrics.GRPCDuration.WithLabelValues(fullMethod).Observe(time.Since(start).Seconds())
	return err
}

func GRPCMetricsUnary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		err = observeGRPC(info.FullMethod, func() error {
			var callErr error
			resp, callErr = handler(ctx, req)
			return callErr
		})
		return resp, err
	}
}

func GRPCMetricsStream() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		return observeGRPC(info.FullMethod, func() error { return handler(srv, ss) })
	}
}

func authenticateGRPC(ctx context.Context, tokens *token.Service, fullMethod string) (context.Context, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	var authState token.AuthState
	authenticated := false
	if vals := md.Get("authorization"); len(vals) > 0 {
		if raw, ok := strings.CutPrefix(vals[0], "Bearer "); ok && raw != "" {
			if st, err := tokens.ParseAccess(raw); err == nil {
				authState = st
				authenticated = true
			}
		}
	}
	if !authenticated {
		if IsPublicGRPCMethod(fullMethod) {
			return ctx, nil
		}
		metrics.AuthDenied.WithLabelValues(strings.ToLower(errorcode.Unauthorized)).Inc()
		slog.WarnContext(ctx, "AUTH_DENIED",
			slog.String("method", fullMethod),
			slog.String("code", errorcode.Unauthorized),
			slog.String("ip", GRPCClientIP(ctx)),
			slog.String("request_id", grpcerr.RequestIDFrom(ctx)),
		)
		return nil, grpcerr.Status(ctx, codes.Unauthenticated, errorcode.Unauthorized, "Valid authentication is required")
	}

	tenantID := authState.DefaultTenantID
	if vals := md.Get("x-tenant-id"); len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
		requested, err := strconv.ParseInt(strings.TrimSpace(vals[0]), 10, 64)
		if err != nil {
			return nil, grpcerr.InvalidArgument(ctx, "x-tenant-id must be a tenant id")
		}
		if !slices.Contains(authState.TenantIDs, requested) {
			metrics.AuthDenied.WithLabelValues(strings.ToLower(errorcode.ForbiddenTenant)).Inc()
			slog.WarnContext(ctx, "AUTH_DENIED",
				slog.String("method", fullMethod),
				slog.String("code", errorcode.ForbiddenTenant),
				slog.String("user", authState.Email),
				slog.Int64("requested_tenant", requested),
				slog.String("ip", GRPCClientIP(ctx)),
				slog.String("request_id", grpcerr.RequestIDFrom(ctx)),
			)
			return nil, grpcerr.Status(ctx, codes.PermissionDenied, errorcode.ForbiddenTenant, "You are not a member of the requested tenant")
		}
		tenantID = requested
	}
	metrics.AuthAuthenticated.Inc()
	return types.WithTenant(ctx, types.TenantContext{
		TenantID:  tenantID,
		UserID:    authState.UserID,
		UserEmail: authState.Email,
		UserRole:  authState.Role,
	}), nil
}

func GRPCAuthUnary(tokens *token.Service) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		authedCtx, err := authenticateGRPC(ctx, tokens, info.FullMethod)
		if err != nil {
			return nil, err
		}
		return handler(authedCtx, req)
	}
}

func GRPCAuthStream(tokens *token.Service) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		authedCtx, err := authenticateGRPC(ss.Context(), tokens, info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, &wrappedStream{ServerStream: ss, ctx: authedCtx})
	}
}

type tenantStreamCounter struct {
	mu     sync.Mutex
	max    int
	active map[int64]int
}

func newTenantStreamCounter(maxPerTenant int) *tenantStreamCounter {
	return &tenantStreamCounter{max: maxPerTenant, active: make(map[int64]int)}
}

func (c *tenantStreamCounter) acquire(tenantID int64) bool {
	if tenantID == 0 {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active[tenantID] >= c.max {
		return false
	}
	c.active[tenantID]++
	return true
}

func (c *tenantStreamCounter) release(tenantID int64) {
	if tenantID == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active[tenantID] <= 1 {
		delete(c.active, tenantID)
		return
	}
	c.active[tenantID]--
}

func GRPCRateLimitUnary(limiter *TenantLimiter) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		tenantID := types.TenantFrom(ctx).TenantID
		if !limiter.Allow(tenantID) {
			metrics.APIRateLimitedTotal.WithLabelValues(strconv.FormatInt(tenantID, 10)).Inc()
			return nil, grpcerr.Status(ctx, codes.ResourceExhausted, errorcode.RateLimited, "Too many requests")
		}
		return handler(ctx, req)
	}
}

func GRPCRateLimitStream(limiter *TenantLimiter, maxStreamsPerTenant int) grpc.StreamServerInterceptor {
	counter := newTenantStreamCounter(maxStreamsPerTenant)
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx := ss.Context()
		tenantID := types.TenantFrom(ctx).TenantID
		if !limiter.Allow(tenantID) {
			metrics.APIRateLimitedTotal.WithLabelValues(strconv.FormatInt(tenantID, 10)).Inc()
			return grpcerr.Status(ctx, codes.ResourceExhausted, errorcode.RateLimited, "Too many requests")
		}
		if !counter.acquire(tenantID) {
			return grpcerr.Status(ctx, codes.ResourceExhausted, errorcode.RateLimited, "Too many concurrent streams")
		}
		defer counter.release(tenantID)
		return handler(srv, ss)
	}
}
