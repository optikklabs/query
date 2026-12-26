package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/shared"
	contracts "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo     *Repository
	tokens   *token.Service
	attempts *loginAttempts
	sender   PasswordResetSender
}

func NewService(repo *Repository, tokens *token.Service, emailCfg config.EmailConfig, appBaseURL string) *Service {
	sender := PasswordResetSender(noopPasswordResetSender{})
	if emailCfg.ResendVerificationEnabled {
		resetURL := strings.TrimRight(strings.TrimSpace(appBaseURL), "/") + "/reset-password"
		sender = NewResendPasswordResetSender(emailCfg.ResendAPIKey, emailCfg.From, resetURL)
	}
	return &Service{
		repo:     repo,
		tokens:   tokens,
		attempts: &loginAttempts{entries: make(map[string]attempt)},
		sender:   sender,
	}
}

func (s *Service) Login(ctx context.Context, req LoginRequest, clientIP string) (LoginResponse, string, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !s.attempts.allow(email, clientIP) {
		return LoginResponse{}, "", errorcode.RateLimitedError{Msg: "Too many login attempts. Try again later."}
	}

	user, err := s.repo.FindActiveUserByEmail(ctx, email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return LoginResponse{}, "", fmt.Errorf("failed to look up user: %w", err)
	}
	// An unknown email fails the same way as a wrong password.
	if err != nil || !shared.PasswordIsValid(user.PasswordHash, req.Password) {
		s.attempts.fail(email, clientIP)
		return LoginResponse{}, "", errorcode.ValidationError{Msg: "Invalid email or password"}
	}
	s.attempts.reset(email, clientIP)

	response, refresh, err := s.issueTokens(ctx, user, token.NewFamilyID(), shared.ClientTypeWeb, SessionMeta{ClientIP: clientIP}, s.tokens.RefreshTTL())
	if err != nil {
		return LoginResponse{}, "", err
	}

	slog.InfoContext(ctx, "AUTH_EVENT login_success", slog.Int64("user_id", user.ID), slog.String("email", user.Email), slog.String("ip", clientIP))
	return response, refresh, nil
}

func (s *Service) IssueTokens(ctx context.Context, user shared.AuthUser) (LoginResponse, string, error) {
	return s.issueTokens(ctx, user, token.NewFamilyID(), shared.ClientTypeWeb, SessionMeta{}, s.tokens.RefreshTTL())
}

func (s *Service) FindActiveUser(ctx context.Context, userID int64) (shared.AuthUser, error) {
	return s.repo.FindAuthUserByID(ctx, userID)
}

// IssueCLITokens issues an access JWT and a CLI-scoped refresh token (never
// transported via browser cookies).
func (s *Service) IssueCLITokens(ctx context.Context, user shared.AuthUser, meta SessionMeta) (CLISessionResponse, error) {
	ttl := s.tokens.CLIRefreshTTL()
	response, refresh, err := s.issueTokens(ctx, user, token.NewFamilyID(), shared.ClientTypeCLI, meta, ttl)
	if err != nil {
		return CLISessionResponse{}, err
	}
	return CLISessionResponse{
		LoginResponse:    response,
		ExpiresIn:        int(s.tokens.AccessTTL().Seconds()),
		RefreshToken:     refresh,
		RefreshExpiresIn: int(ttl.Seconds()),
	}, nil
}

func (s *Service) RevokeCLIRefreshToken(ctx context.Context, refreshToken string) error {
	trimmed := strings.TrimSpace(refreshToken)
	if trimmed == "" {
		return nil
	}
	return s.repo.RevokeCLIFamilyByToken(ctx, token.HashSecret(trimmed))
}

func (s *Service) ListCLISessions(ctx context.Context, userID int64) ([]shared.CLISessionSummary, error) {
	return s.repo.ListCLISessions(ctx, userID)
}

func (s *Service) RevokeCLISession(ctx context.Context, userID int64, familyID string) error {
	err := s.repo.RevokeCLISession(ctx, userID, strings.TrimSpace(familyID))
	if errors.Is(err, sql.ErrNoRows) {
		return errorcode.NotFoundError{Msg: "CLI session not found"}
	}
	return err
}

func (s *Service) issueTokens(ctx context.Context, user shared.AuthUser, familyID, clientType string, meta SessionMeta, refreshTTL time.Duration) (LoginResponse, string, error) {
	response, err := s.buildAuthContextResponse(ctx, user)
	if err != nil {
		return LoginResponse{}, "", err
	}

	access, err := s.signAccess(user, response.Tenant.ID)
	if err != nil {
		return LoginResponse{}, "", err
	}

	raw, hash := token.GenerateRefreshToken()
	expiresAt := time.Now().UTC().Add(refreshTTL)
	if err := s.repo.InsertRefreshToken(ctx, user.ID, familyID, hash, clientType, meta, expiresAt); err != nil {
		return LoginResponse{}, "", fmt.Errorf("failed to issue refresh token: %w", err)
	}

	return LoginResponse{AuthContextResponse: response, AccessToken: access}, raw, nil
}

func (s *Service) signAccess(user shared.AuthUser, tenantID int64) (string, error) {
	access, err := s.tokens.SignAccess(token.AuthState{
		UserID:          user.ID,
		Email:           user.Email,
		Role:            user.Role,
		DefaultTenantID: tenantID,
		TenantIDs:       []int64{tenantID},
	})
	if err != nil {
		return "", fmt.Errorf("failed to issue access token: %w", err)
	}
	return access, nil
}

func (s *Service) Logout(ctx context.Context, tenant contracts.TenantContext, refreshTokens []string, clientIP string) shared.MessageResponse {
	for _, refreshToken := range refreshTokens {
		if err := s.repo.RevokeRefreshToken(ctx, token.HashSecret(refreshToken)); err != nil {
			slog.WarnContext(ctx, "AUTH_EVENT logout_revoke_failed", slog.Int64("user_id", tenant.UserID), slog.Any("error", err))
		}
	}
	if tenant.UserID > 0 {
		slog.InfoContext(ctx, "AUTH_EVENT logout", slog.Int64("user_id", tenant.UserID), slog.String("email", tenant.UserEmail), slog.String("ip", clientIP))
	}
	return shared.MessageResponse{Message: "Logged out successfully"}
}

func (s *Service) buildAuthContextResponse(ctx context.Context, user shared.AuthUser) (AuthContextResponse, error) {
	tenant, err := s.tenantForUser(ctx, user.TenantID)
	if err != nil {
		slog.WarnContext(ctx, "AUTH_EVENT tenant_fetch_failed", slog.Int64("user_id", user.ID), slog.String("email", user.Email), slog.Any("error", err))

		return AuthContextResponse{}, err
	}

	tenant.Role = user.Role

	return AuthContextResponse{
		User: AuthUserSummary{
			ID:    user.ID,
			Email: user.Email,
			Name:  user.Name,
		},
		Tenant: tenant,
	}, nil
}

func (s *Service) tenantForUser(ctx context.Context, tenantID int64) (AuthTenantSummary, error) {
	tenant, err := s.repo.FindTenantByID(ctx, tenantID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AuthTenantSummary{}, errorcode.ValidationError{Msg: "Account has no active tenant"}
		}
		return AuthTenantSummary{}, err
	}
	if !tenant.Active {
		if tenant.AccountStatus == "suspended" {
			return AuthTenantSummary{}, errorcode.TrialExpiredError{Msg: "Your free trial has ended. Add a payment method to resume."}
		}
		return AuthTenantSummary{}, errorcode.ValidationError{Msg: "Account has no active tenant"}
	}

	return AuthTenantSummary{
		ID:   tenant.ID,
		Name: tenant.Name,

		AccountStatus: tenant.AccountStatus,
		TrialEndsAtMs: nullable.TimePtrMs(tenant.TrialEndsAt),
	}, nil
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return errorcode.ValidationError{Msg: "Email is required"}
	}

	user, err := s.repo.FindActiveUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("failed to lookup user: %w", err)
	}

	hash := ""
	if user.PasswordHash != nil {
		hash = *user.PasswordHash
	}

	resetToken, err := s.tokens.SignPasswordReset(user.ID, hash)
	if err != nil {
		return fmt.Errorf("failed to generate reset token: %w", err)
	}

	if err := s.sender.SendPasswordReset(ctx, user.Email, resetToken); err != nil {
		return fmt.Errorf("failed to send password reset email: %w", err)
	}

	slog.InfoContext(ctx, "AUTH_EVENT forgot_password_requested", slog.Int64("user_id", user.ID))
	return nil
}

func (s *Service) ResetPassword(ctx context.Context, tokenStr string, newPassword string) error {
	if len(newPassword) < shared.MinPasswordLength {
		return errorcode.ValidationError{Msg: "Password must be at least 8 characters"}
	}

	userID, err := token.ResetTokenSubject(tokenStr)
	if err != nil {
		return errorcode.UnauthorizedError{Msg: "Invalid reset token"}
	}
	user, err := s.repo.FindAuthUserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return errorcode.UnauthorizedError{Msg: "Invalid reset token"}
	}
	if err != nil {
		return fmt.Errorf("failed to look up user: %w", err)
	}

	hash := ""
	if user.PasswordHash != nil {
		hash = *user.PasswordHash
	}

	verifiedUserID, err := s.tokens.ParsePasswordReset(tokenStr, hash)
	if err != nil || verifiedUserID != userID {
		return errorcode.UnauthorizedError{Msg: "Invalid or expired reset token"}
	}

	return s.setPassword(ctx, userID, newPassword, "AUTH_EVENT password_reset_success")
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, currentPassword, newPassword string) error {
	if len(newPassword) < shared.MinPasswordLength {
		return errorcode.ValidationError{Msg: "New password must be at least 8 characters"}
	}

	user, err := s.repo.FindAuthUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to lookup user: %w", err)
	}

	if !shared.PasswordIsValid(user.PasswordHash, currentPassword) {
		return errorcode.ValidationError{Msg: "Invalid current password"}
	}

	return s.setPassword(ctx, userID, newPassword, "AUTH_EVENT password_changed")
}

func (s *Service) setPassword(ctx context.Context, userID int64, newPassword, event string) error {
	newHash, err := shared.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	if err := s.repo.UpdatePasswordAndRevokeSessions(ctx, userID, newHash); err != nil {
		return fmt.Errorf("failed to update password and revoke existing sessions: %w", err)
	}
	slog.InfoContext(ctx, event, slog.Int64("user_id", userID))
	return nil
}

const cliAuthCodeTTL = 2 * time.Minute

func (s *Service) AuthorizeCLI(ctx context.Context, userID int64, req CLIAuthorizeRequest) (CLIAuthorizeResponse, error) {
	if err := ValidateLoopbackRedirectURI(req.RedirectURI); err != nil {
		return CLIAuthorizeResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}
	if err := ValidateCodeChallenge(req.CodeChallenge, req.CodeChallengeMethod); err != nil {
		return CLIAuthorizeResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}
	rawCode := shared.GenerateSecretToken()
	expiresAt := time.Now().UTC().Add(cliAuthCodeTTL)
	if err := s.repo.InsertCLIAuthCode(ctx, token.HashSecret(rawCode), userID, req.CodeChallenge, req.RedirectURI, strings.TrimSpace(req.DeviceName), expiresAt); err != nil {
		return CLIAuthorizeResponse{}, fmt.Errorf("failed to store authorization code: %w", err)
	}
	slog.InfoContext(ctx, "AUTH_EVENT cli_authorize", slog.Int64("user_id", userID))
	return CLIAuthorizeResponse{Code: rawCode, ExpiresIn: int(cliAuthCodeTTL.Seconds())}, nil
}

func (s *Service) ExchangeCLICode(ctx context.Context, req CLITokenRequest, clientIP string) (CLISessionResponse, error) {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return CLISessionResponse{}, errorcode.ValidationError{Msg: "code is required"}
	}
	if err := ValidateLoopbackRedirectURI(req.RedirectURI); err != nil {
		return CLISessionResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}
	hash := token.HashSecret(code)
	rec, err := s.repo.FindCLIAuthCode(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid or expired authorization code"}
	}
	if err != nil {
		return CLISessionResponse{}, fmt.Errorf("failed to look up authorization code: %w", err)
	}
	now := time.Now().UTC()
	if rec.ConsumedAt != nil || now.After(rec.ExpiresAt) {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid or expired authorization code"}
	}
	if rec.RedirectURI != req.RedirectURI {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "redirectUri mismatch"}
	}
	if !VerifyPKCE(req.CodeVerifier, rec.CodeChallenge) {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid PKCE code_verifier"}
	}
	if err := s.repo.ConsumeCLIAuthCode(ctx, hash, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Authorization code already used"}
		}
		return CLISessionResponse{}, fmt.Errorf("failed to consume authorization code: %w", err)
	}
	user, err := s.FindActiveUser(ctx, rec.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "User is no longer active"}
	}
	if err != nil {
		return CLISessionResponse{}, fmt.Errorf("failed to load authorized user: %w", err)
	}
	var deviceName string
	if rec.DeviceName != nil {
		deviceName = *rec.DeviceName
	}
	res, err := s.IssueCLITokens(ctx, user, SessionMeta{DeviceName: deviceName, ClientIP: clientIP})
	if err != nil {
		return CLISessionResponse{}, err
	}
	slog.InfoContext(ctx, "AUTH_EVENT cli_token_exchange", slog.Int64("user_id", user.ID), slog.String("email", user.Email), slog.String("ip", clientIP))
	return res, nil
}
