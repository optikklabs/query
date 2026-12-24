package device

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/auth"
	"github.com/optikklabs/query/internal/modules/user/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

const (
	deviceCodeTTL   = 10 * time.Minute
	devicePollEvery = 5 * time.Second
)

var (
	ErrDeviceAuthPending  = errors.New("authorization_pending")
	ErrDeviceSlowDown     = errors.New("slow_down")
	ErrDeviceExpired      = errors.New("expired_token")
	ErrDeviceAccessDenied = errors.New("access_denied")
)

type Service struct {
	repo       *Repository
	issuer     *auth.Service
	appBaseURL string
}

func NewService(repo *Repository, issuer *auth.Service, appBaseURL string) *Service {
	return &Service{
		repo:       repo,
		issuer:     issuer,
		appBaseURL: strings.TrimRight(strings.TrimSpace(appBaseURL), "/"),
	}
}

func (s *Service) StartDeviceAuth(ctx context.Context, deviceName, clientIP string) (DeviceCodeResponse, error) {
	deviceCode, userCode := shared.GenerateSecretToken(), shared.GenerateUserCode()
	expiresAt := time.Now().UTC().Add(deviceCodeTTL)
	if err := s.repo.InsertDeviceCode(ctx, token.HashSecret(deviceCode), userCode, strings.TrimSpace(deviceName), clientIP, expiresAt); err != nil {
		return DeviceCodeResponse{}, fmt.Errorf("failed to store device code: %w", err)
	}
	verifyURI := s.appBaseURL + "/device"
	return DeviceCodeResponse{
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURI:         verifyURI,
		VerificationURIComplete: verifyURI + "?userCode=" + url.QueryEscape(userCode),
		Interval:                int(devicePollEvery.Seconds()),
		ExpiresIn:               int(deviceCodeTTL.Seconds()),
	}, nil
}

func (s *Service) PollDeviceToken(ctx context.Context, deviceCode, clientIP string) (auth.CLISessionResponse, error) {
	hash := token.HashSecret(deviceCode)
	record, err := s.repo.FindDeviceCode(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.CLISessionResponse{}, ErrDeviceExpired
	}
	if err != nil {
		return auth.CLISessionResponse{}, fmt.Errorf("failed to look up device code: %w", err)
	}

	now := time.Now().UTC()
	if status := evaluateDeviceCode(record, now); status != nil {
		if errors.Is(status, ErrDeviceAuthPending) {
			if err := s.repo.TouchDeviceCodePolled(ctx, hash, now); err != nil {
				slog.WarnContext(ctx, "AUTH_EVENT device_poll_touch_failed", slog.Any("error", err))
			}
		}
		return auth.CLISessionResponse{}, status
	}

	user, err := s.issuer.FindActiveUser(ctx, *record.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Approved user is no longer active"}
	}
	if err != nil {
		return auth.CLISessionResponse{}, fmt.Errorf("failed to load approved user: %w", err)
	}
	if err := s.repo.ConsumeDeviceCode(ctx, hash, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.CLISessionResponse{}, ErrDeviceExpired
		}
		return auth.CLISessionResponse{}, fmt.Errorf("failed to consume device code: %w", err)
	}

	var deviceName string
	if record.DeviceName != nil {
		deviceName = *record.DeviceName
	}
	response, err := s.issuer.IssueCLITokens(ctx, user, auth.SessionMeta{
		DeviceName: deviceName,
		ClientIP:   clientIP,
	})
	if err != nil {
		return auth.CLISessionResponse{}, err
	}
	slog.InfoContext(ctx, "AUTH_EVENT device_login_success", slog.Int64("user_id", user.ID), slog.String("email", user.Email))
	return response, nil
}

func evaluateDeviceCode(record shared.DeviceCodeRecord, now time.Time) error {
	switch {
	case now.After(record.ExpiresAt) || record.ConsumedAt != nil:
		return ErrDeviceExpired
	case record.DeniedAt != nil:
		return ErrDeviceAccessDenied
	case record.LastPolledAt != nil && now.Sub(*record.LastPolledAt) < devicePollEvery:
		return ErrDeviceSlowDown
	case record.ApprovedAt == nil || record.UserID == nil:
		return ErrDeviceAuthPending
	default:
		return nil
	}
}

func (s *Service) LookupPendingDevice(ctx context.Context, userCode string) (DeviceLookupResponse, error) {
	record, err := s.lookupActionable(ctx, userCode)
	if err != nil {
		return DeviceLookupResponse{}, err
	}
	return DeviceLookupResponse{
		UserCode:   record.UserCode,
		DeviceName: record.DeviceName,
		ClientIP:   record.ClientIP,
		ExpiresAt:  record.ExpiresAt,
	}, nil
}

func (s *Service) ApproveDeviceCode(ctx context.Context, userCode string, userID int64) error {
	return s.decideDeviceCode(ctx, userCode, userID, true)
}

func (s *Service) DenyDeviceCode(ctx context.Context, userCode string, userID int64) error {
	return s.decideDeviceCode(ctx, userCode, userID, false)
}

func (s *Service) decideDeviceCode(ctx context.Context, userCode string, userID int64, approve bool) error {
	if _, err := s.lookupActionable(ctx, userCode); err != nil {
		return err
	}
	alreadyDecided := errorcode.ValidationError{Msg: "This code has already been processed."}
	return dbutil.NoRowsAs(s.repo.DecideDeviceCode(ctx, userCode, userID, time.Now().UTC(), approve), alreadyDecided)
}

func (s *Service) lookupActionable(ctx context.Context, userCode string) (shared.DeviceCodeRecord, error) {
	record, err := s.repo.FindDeviceCodeByUserCode(ctx, userCode)
	if errors.Is(err, sql.ErrNoRows) {
		return shared.DeviceCodeRecord{}, errorcode.ValidationError{Msg: "Unknown or expired code"}
	}
	if err != nil {
		return shared.DeviceCodeRecord{}, fmt.Errorf("failed to look up device code: %w", err)
	}
	if time.Now().UTC().After(record.ExpiresAt) || record.ConsumedAt != nil {
		return shared.DeviceCodeRecord{}, errorcode.ValidationError{Msg: "This code has expired. Start a new login from the CLI."}
	}
	if record.ApprovedAt != nil || record.DeniedAt != nil {
		return shared.DeviceCodeRecord{}, errorcode.ValidationError{Msg: "This code has already been processed."}
	}
	return record, nil
}
