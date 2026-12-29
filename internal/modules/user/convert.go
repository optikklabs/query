package user

import (
	authv1 "github.com/optikklabs/proto/gen/go/optikk/query/auth/v1"
	"github.com/optikklabs/query/internal/modules/user/auth"
)

func toProtoAuthUser(u auth.AuthUserSummary) *authv1.AuthUserSummary {
	return &authv1.AuthUserSummary{Id: u.ID, Email: u.Email, Name: u.Name}
}

func toProtoAuthTenant(t auth.AuthTenantSummary) *authv1.AuthTenantSummary {
	return &authv1.AuthTenantSummary{
		Id:            t.ID,
		Name:          t.Name,
		Role:          t.Role,
		AccountStatus: t.AccountStatus,
		TrialEndsAtMs: t.TrialEndsAtMs,
	}
}

func toProtoCLISession(s auth.CLISessionResponse) *authv1.CLISession {
	return &authv1.CLISession{
		User:             toProtoAuthUser(s.User),
		Tenant:           toProtoAuthTenant(s.Tenant),
		AccessToken:      s.AccessToken,
		ExpiresIn:        int32(s.ExpiresIn),
		RefreshToken:     s.RefreshToken,
		RefreshExpiresIn: int32(s.RefreshExpiresIn),
	}
}
