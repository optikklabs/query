package tenant

import accountv1 "github.com/optikklabs/proto/gen/go/optikk/query/account/v1"

func toProtoTenant(t TenantResponse) *accountv1.TenantResponse {
	return &accountv1.TenantResponse{
		Id:           t.ID,
		Name:         t.Name,
		Active:       t.Active,
		ApiKey:       t.APIKey,
		ApiKeyPrefix: t.APIKeyPrefix,
		CreatedAtMs:  t.CreatedAtMs,
	}
}
