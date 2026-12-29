package user

import (
	"context"
	"errors"
	"strings"
	"time"

	"google.golang.org/grpc"

	authv1 "github.com/optikklabs/proto/gen/go/optikk/query/auth/v1"
	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	"github.com/optikklabs/query/internal/infra/middleware"
	"github.com/optikklabs/query/internal/modules/user/auth"
	"github.com/optikklabs/query/internal/modules/user/device"
	"github.com/optikklabs/query/internal/modules/user/signup"
	"github.com/optikklabs/query/internal/shared/contracts"
)

const deviceWatchMaxLifetime = 11 * time.Minute

func RegisterGRPC(srv grpc.ServiceRegistrar, authSvc *auth.Service, deviceSvc *device.Service, signupSvc *signup.Service) {
	authv1.RegisterAuthServiceServer(srv, &grpcHandler{
		auth:   authSvc,
		device: deviceSvc,
		signup: signupSvc,
	})
}

type grpcHandler struct {
	authv1.UnimplementedAuthServiceServer
	auth   *auth.Service
	device *device.Service
	signup *signup.Service
}

func (g *grpcHandler) Signup(ctx context.Context, req *authv1.SignupRequest) (*authv1.SignupResponse, error) {
	res, err := g.signup.Signup(ctx, signup.SignupRequest{
		Email:         req.Email,
		Password:      req.Password,
		Name:          req.Name,
		TenantName:    req.TenantName,
		AcceptedTerms: req.AcceptedTerms,
	})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to create account")
	}
	out := &authv1.SignupResponse{Message: res.Message, ApiKey: res.APIKey}
	if res.Session != nil {
		out.User = toProtoAuthUser(res.Session.User)
		out.Tenant = toProtoAuthTenant(res.Session.Tenant)
		out.AccessToken = res.Session.AccessToken
	}
	return out, nil
}

func (g *grpcHandler) VerifyEmail(ctx context.Context, req *authv1.VerifyEmailRequest) (*authv1.VerifyEmailResponse, error) {
	resp, _, apiKey, err := g.signup.VerifyEmail(ctx, req.Token)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Unable to verify email")
	}
	return &authv1.VerifyEmailResponse{
		User:        toProtoAuthUser(resp.User),
		Tenant:      toProtoAuthTenant(resp.Tenant),
		AccessToken: resp.AccessToken,
		ApiKey:      apiKey,
	}, nil
}

func (g *grpcHandler) ForgotPassword(ctx context.Context, req *authv1.ForgotPasswordRequest) (*commonv1.OKResponse, error) {
	if err := g.auth.ForgotPassword(ctx, req.Email); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to process forgot password request")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) ResetPassword(ctx context.Context, req *authv1.ResetPasswordRequest) (*commonv1.OKResponse, error) {
	if err := g.auth.ResetPassword(ctx, req.Token, req.Password); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to reset password")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) ChangePassword(ctx context.Context, req *authv1.ChangePasswordRequest) (*commonv1.OKResponse, error) {
	if err := g.auth.ChangePassword(ctx, contracts.TenantFrom(ctx).UserID, req.CurrentPassword, req.NewPassword); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to change password")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) RefreshCLIToken(ctx context.Context, req *authv1.RefreshCLITokenRequest) (*authv1.CLISession, error) {
	resp, err := g.auth.RefreshCLI(ctx, req.RefreshToken, auth.SessionMeta{ClientIP: middleware.GRPCClientIP(ctx)})
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to refresh CLI session")
	}
	return toProtoCLISession(resp), nil
}

func (g *grpcHandler) RevokeCLIToken(ctx context.Context, req *authv1.RevokeCLITokenRequest) (*commonv1.OKResponse, error) {
	if err := g.auth.RevokeCLIRefreshToken(ctx, req.RefreshToken); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to revoke CLI session")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}

func (g *grpcHandler) StartDeviceAuth(ctx context.Context, req *authv1.StartDeviceAuthRequest) (*authv1.DeviceCodeResponse, error) {
	resp, err := g.device.StartDeviceAuth(ctx, req.DeviceName, middleware.GRPCClientIP(ctx))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to start device authorization")
	}
	return &authv1.DeviceCodeResponse{
		DeviceCode:              resp.DeviceCode,
		UserCode:                resp.UserCode,
		VerificationUri:         resp.VerificationURI,
		VerificationUriComplete: resp.VerificationURIComplete,
		Interval:                int32(resp.Interval),
		ExpiresIn:               int32(resp.ExpiresIn),
	}, nil
}

func (g *grpcHandler) PollDeviceToken(ctx context.Context, req *authv1.PollDeviceTokenRequest) (*authv1.PollDeviceTokenResponse, error) {
	session, err := g.device.PollDeviceToken(ctx, strings.TrimSpace(req.DeviceCode), middleware.GRPCClientIP(ctx))
	switch {
	case err == nil:
		return &authv1.PollDeviceTokenResponse{
			Status:  authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_COMPLETE,
			Session: toProtoCLISession(session),
		}, nil
	case errors.Is(err, device.ErrDeviceAuthPending):
		return &authv1.PollDeviceTokenResponse{Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_PENDING}, nil
	case errors.Is(err, device.ErrDeviceSlowDown):
		return &authv1.PollDeviceTokenResponse{Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_SLOW_DOWN}, nil
	case errors.Is(err, device.ErrDeviceAccessDenied):
		return &authv1.PollDeviceTokenResponse{Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_ACCESS_DENIED}, nil
	case errors.Is(err, device.ErrDeviceExpired):
		return &authv1.PollDeviceTokenResponse{Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_EXPIRED}, nil
	default:
		return nil, grpcerr.FromService(ctx, err, "Failed to poll device token")
	}
}

func (g *grpcHandler) WatchDeviceAuth(req *authv1.WatchDeviceAuthRequest, stream grpc.ServerStreamingServer[authv1.WatchDeviceAuthResponse]) error {
	ctx := stream.Context()
	deviceCode := strings.TrimSpace(req.DeviceCode)
	if deviceCode == "" {
		return grpcerr.InvalidArgument(ctx, "device_code is required")
	}
	clientIP := middleware.GRPCClientIP(ctx)
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(deviceWatchMaxLifetime)
	lastSent := time.Time{}

	for {
		session, err := g.device.CheckDeviceToken(ctx, deviceCode, clientIP)
		switch {
		case err == nil:
			return stream.Send(&authv1.WatchDeviceAuthResponse{
				Status:  authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_COMPLETE,
				Session: toProtoCLISession(session),
			})
		case errors.Is(err, device.ErrDeviceAccessDenied):
			return stream.Send(&authv1.WatchDeviceAuthResponse{
				Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_ACCESS_DENIED,
			})
		case errors.Is(err, device.ErrDeviceExpired):
			return stream.Send(&authv1.WatchDeviceAuthResponse{
				Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_EXPIRED,
			})
		case errors.Is(err, device.ErrDeviceAuthPending):
			if lastSent.IsZero() || time.Since(lastSent) >= grpcutil.StreamHeartbeatInterval {
				if sendErr := stream.Send(&authv1.WatchDeviceAuthResponse{
					Status:    authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_PENDING,
					Heartbeat: !lastSent.IsZero(),
				}); sendErr != nil {
					return sendErr
				}
				lastSent = time.Now()
			}
		default:
			return grpcerr.FromService(ctx, err, "Failed to watch device authorization")
		}
		if time.Now().After(deadline) {
			return stream.Send(&authv1.WatchDeviceAuthResponse{
				Status: authv1.DeviceAuthStatus_DEVICE_AUTH_STATUS_EXPIRED,
			})
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (g *grpcHandler) ApproveDevice(ctx context.Context, req *authv1.ApproveDeviceRequest) (*commonv1.OKResponse, error) {
	userCode := strings.ToUpper(strings.TrimSpace(req.UserCode))
	if userCode == "" {
		return nil, grpcerr.InvalidArgument(ctx, "user_code is required")
	}
	if err := g.device.ApproveDeviceCode(ctx, userCode, contracts.TenantFrom(ctx).UserID); err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to approve device")
	}
	return &commonv1.OKResponse{Ok: true}, nil
}
