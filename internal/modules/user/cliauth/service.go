package cliauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/auth"
	"github.com/optikklabs/query/internal/modules/user/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

const authCodeTTL = 2 * time.Minute

type Service struct {
	repo   *Repository
	issuer *auth.Service
}

func NewService(repo *Repository, issuer *auth.Service) *Service {
	return &Service{repo: repo, issuer: issuer}
}

func (s *Service) Authorize(ctx context.Context, userID int64, req AuthorizeRequest) (AuthorizeResponse, error) {
	if err := ValidateLoopbackRedirectURI(req.RedirectURI); err != nil {
		return AuthorizeResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}
	if err := ValidateCodeChallenge(req.CodeChallenge, req.CodeChallengeMethod); err != nil {
		return AuthorizeResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}

	rawCode := shared.GenerateSecretToken()
	expiresAt := time.Now().UTC().Add(authCodeTTL)
	if err := s.repo.InsertAuthCode(ctx, token.HashSecret(rawCode), userID, req.CodeChallenge, req.RedirectURI, strings.TrimSpace(req.DeviceName), expiresAt); err != nil {
		return AuthorizeResponse{}, fmt.Errorf("failed to store authorization code: %w", err)
	}
	slog.InfoContext(ctx, "AUTH_EVENT cli_authorize", slog.Int64("user_id", userID))
	return AuthorizeResponse{Code: rawCode, ExpiresIn: int(authCodeTTL.Seconds())}, nil
}

func (s *Service) ExchangeCode(ctx context.Context, req TokenRequest, clientIP string) (auth.CLISessionResponse, error) {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return auth.CLISessionResponse{}, errorcode.ValidationError{Msg: "code is required"}
	}
	if err := ValidateLoopbackRedirectURI(req.RedirectURI); err != nil {
		return auth.CLISessionResponse{}, errorcode.ValidationError{Msg: err.Error()}
	}

	hash := token.HashSecret(code)
	rec, err := s.repo.FindAuthCode(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid or expired authorization code"}
	}
	if err != nil {
		return auth.CLISessionResponse{}, fmt.Errorf("failed to look up authorization code: %w", err)
	}

	now := time.Now().UTC()
	if rec.ConsumedAt != nil || now.After(rec.ExpiresAt) {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid or expired authorization code"}
	}
	if rec.RedirectURI != req.RedirectURI {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "redirectUri mismatch"}
	}
	if !VerifyPKCE(req.CodeVerifier, rec.CodeChallenge) {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid PKCE code_verifier"}
	}

	if err := s.repo.ConsumeAuthCode(ctx, hash, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Authorization code already used"}
		}
		return auth.CLISessionResponse{}, fmt.Errorf("failed to consume authorization code: %w", err)
	}

	user, err := s.issuer.FindActiveUser(ctx, rec.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "User is no longer active"}
	}
	if err != nil {
		return auth.CLISessionResponse{}, fmt.Errorf("failed to load authorized user: %w", err)
	}

	var deviceName string
	if rec.DeviceName != nil {
		deviceName = *rec.DeviceName
	}
	res, err := s.issuer.IssueCLITokens(ctx, user, auth.SessionMeta{
		DeviceName: deviceName,
		ClientIP:   clientIP,
	})
	if err != nil {
		return auth.CLISessionResponse{}, err
	}
	slog.InfoContext(ctx, "AUTH_EVENT cli_token_exchange", slog.Int64("user_id", user.ID), slog.String("email", user.Email), slog.String("ip", clientIP))
	return res, nil
}
