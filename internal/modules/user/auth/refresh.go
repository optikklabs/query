package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type notUsableError struct {
	reason string
	// familyID is set when a revoked family member was replayed (suspected
	// token theft); the caller revokes the family if nothing else validates.
	familyID string
}

func (e *notUsableError) Error() string { return "refresh token not usable: " + e.reason }

// refreshReuseGrace tolerates replays of a just-rotated token (parallel
// refreshes from the same browser or CLI) without treating them as theft.
const refreshReuseGrace = 60 * time.Second

// Refresh validates web cookie candidates and rotates the one that matches.
// The returned string is the new refresh token ("" when rotation was skipped
// inside the reuse grace window).
func (s *Service) Refresh(ctx context.Context, refreshTokens []string, clientIP string) (LoginResponse, string, error) {
	return s.refreshCandidates(ctx, refreshTokens, SessionMeta{ClientIP: clientIP}, s.tokens.RefreshTTL())
}

// RefreshCLI validates a single CLI refresh token (never cookies) and rotates it.
func (s *Service) RefreshCLI(ctx context.Context, refreshToken string, meta SessionMeta) (CLISessionResponse, error) {
	raw := strings.TrimSpace(refreshToken)
	if raw == "" {
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "refreshToken is required"}
	}
	ttl := s.tokens.CLIRefreshTTL()
	response, newRefresh, err := s.refreshOne(ctx, raw, shared.ClientTypeCLI, meta, ttl)
	if err != nil {
		var notUsable *notUsableError
		if !errors.As(err, &notUsable) {
			slog.WarnContext(ctx, "AUTH_EVENT refresh_error",
				slog.String("client_type", shared.ClientTypeCLI),
				slog.String("ip", meta.ClientIP),
				slog.Any("error", err))
			return CLISessionResponse{}, err
		}
		if notUsable.familyID != "" {
			s.revokeReusedFamily(ctx, notUsable.familyID, shared.ClientTypeCLI, meta.ClientIP)
		}
		slog.WarnContext(ctx, "AUTH_EVENT refresh_rejected",
			slog.String("client_type", shared.ClientTypeCLI),
			slog.String("reason", notUsable.reason),
			slog.String("ip", meta.ClientIP))
		return CLISessionResponse{}, errorcode.UnauthorizedError{Msg: "Invalid or expired refresh token"}
	}
	slog.InfoContext(ctx, "AUTH_EVENT refresh_success",
		slog.Int64("user_id", response.User.ID),
		slog.String("client_type", shared.ClientTypeCLI),
		slog.String("ip", meta.ClientIP))
	res := CLISessionResponse{
		LoginResponse: response,
		ExpiresIn:     int(s.tokens.AccessTTL().Seconds()),
	}
	if newRefresh != "" {
		res.RefreshToken = newRefresh
		res.RefreshExpiresIn = int(ttl.Seconds())
	}
	return res, nil
}

func (s *Service) refreshCandidates(ctx context.Context, refreshTokens []string, meta SessionMeta, ttl time.Duration) (LoginResponse, string, error) {
	seen := make(map[string]struct{}, len(refreshTokens))
	var reasons []string
	reusedFamilies := make(map[string]struct{})
	for _, raw := range refreshTokens {
		if _, dup := seen[raw]; dup {
			continue
		}
		seen[raw] = struct{}{}

		response, newRefresh, err := s.refreshOne(ctx, raw, shared.ClientTypeWeb, meta, ttl)
		if err == nil {
			slog.InfoContext(ctx, "AUTH_EVENT refresh_success",
				slog.Int64("user_id", response.User.ID),
				slog.String("client_type", shared.ClientTypeWeb),
				slog.Int("candidates", len(refreshTokens)),
				slog.String("ip", meta.ClientIP))
			return response, newRefresh, nil
		}

		var notUsable *notUsableError
		if !errors.As(err, &notUsable) {
			slog.WarnContext(ctx, "AUTH_EVENT refresh_error",
				slog.String("client_type", shared.ClientTypeWeb),
				slog.Int("candidates", len(refreshTokens)),
				slog.String("ip", meta.ClientIP),
				slog.Any("error", err))
			return LoginResponse{}, "", err
		}
		if notUsable.familyID != "" {
			reusedFamilies[notUsable.familyID] = struct{}{}
		}
		reasons = append(reasons, notUsable.reason)
	}

	// Reuse detection: a revoked token was replayed with no valid sibling
	// alongside it; assume theft and revoke every token in its family.
	for familyID := range reusedFamilies {
		s.revokeReusedFamily(ctx, familyID, shared.ClientTypeWeb, meta.ClientIP)
	}

	slog.WarnContext(ctx, "AUTH_EVENT refresh_rejected",
		slog.String("client_type", shared.ClientTypeWeb),
		slog.Int("candidates", len(refreshTokens)),
		slog.Any("reasons", reasons),
		slog.String("ip", meta.ClientIP))
	return LoginResponse{}, "", errorcode.UnauthorizedError{Msg: "Invalid or expired refresh token"}
}

func (s *Service) revokeReusedFamily(ctx context.Context, familyID, clientType, clientIP string) {
	if err := s.repo.RevokeFamily(ctx, familyID); err != nil {
		slog.ErrorContext(ctx, "AUTH_EVENT refresh_family_revoke_failed",
			slog.String("family_id", familyID), slog.Any("error", err))
		return
	}
	slog.WarnContext(ctx, "AUTH_EVENT refresh_reuse_detected",
		slog.String("family_id", familyID), slog.String("client_type", clientType), slog.String("ip", clientIP))
}

func (s *Service) refreshOne(ctx context.Context, refreshToken, clientType string, meta SessionMeta, ttl time.Duration) (LoginResponse, string, error) {
	hash := token.HashSecret(refreshToken)
	stored, err := s.repo.FindRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LoginResponse{}, "", &notUsableError{reason: "unknown_token"}
		}
		return LoginResponse{}, "", fmt.Errorf("failed to look up refresh token: %w", err)
	}

	if stored.ClientType != clientType {
		return LoginResponse{}, "", &notUsableError{reason: "client_type_mismatch"}
	}
	if time.Now().UTC().After(stored.ExpiresAt) {
		return LoginResponse{}, "", &notUsableError{reason: "expired"}
	}
	// A revoked token is a replay of a rotated credential. Inside the grace
	// window we honor it without rotating; beyond it we flag family reuse.
	rotate := true
	if stored.RevokedAt != nil {
		if time.Since(*stored.RevokedAt) > refreshReuseGrace {
			return LoginResponse{}, "", &notUsableError{reason: "revoked", familyID: stored.FamilyID}
		}
		rotate = false
	}

	user, err := s.repo.FindAuthUserByID(ctx, stored.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LoginResponse{}, "", &notUsableError{reason: "user_inactive"}
		}
		return LoginResponse{}, "", fmt.Errorf("failed to load user for refresh: %w", err)
	}

	response, err := s.buildAuthContextResponse(ctx, user)
	if err != nil {
		return LoginResponse{}, "", err
	}
	access, err := s.signAccess(user, response.Tenant.ID)
	if err != nil {
		return LoginResponse{}, "", err
	}

	if stored.DeviceName != nil {
		meta.DeviceName = *stored.DeviceName
	}

	var newRefresh string
	if rotate {
		raw, newHash := token.GenerateRefreshToken()
		expiresAt := time.Now().UTC().Add(ttl)
		rotated, err := s.repo.RotateRefreshToken(ctx, hash, user.ID, stored.FamilyID, newHash, clientType, meta, expiresAt)
		if err != nil {
			return LoginResponse{}, "", fmt.Errorf("failed to rotate refresh token: %w", err)
		}
		// A concurrent request rotated this token first; like a replay inside
		// the grace window, answer without issuing a second successor.
		if rotated {
			newRefresh = raw
		}
	}

	return LoginResponse{AuthContextResponse: response, AccessToken: access}, newRefresh, nil
}
