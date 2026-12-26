package tenant

import (
	"context"
	"fmt"

	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/infra/token"
	"github.com/optikklabs/query/internal/modules/user/shared"
)

// Header the ingest service reads the tenant API key from.
const apiKeyHeaderName = "x-api-key"

type Service struct {
	repo      *Repository
	ingestion config.IngestionConfig
}

func NewService(repo *Repository, ingestion config.IngestionConfig) *Service {
	return &Service{repo: repo, ingestion: ingestion}
}

func (s *Service) IngestionEndpoints() IngestionEndpointsResponse {
	return IngestionEndpointsResponse{
		GRPC:       s.ingestion.PublicGRPCEndpoint,
		HTTP:       s.ingestion.PublicHTTPEndpoint,
		HeaderName: apiKeyHeaderName,
	}
}

func (s *Service) RotateAPIKey(ctx context.Context, tenantID int64) (TenantResponse, error) {
	apiKey := shared.GenerateAPIKey()
	resp, err := s.setTenantAPIKey(ctx, tenantID, apiKey)
	if err != nil {
		return TenantResponse{}, err
	}
	resp.APIKey = apiKey
	return resp, nil
}

func (s *Service) RevokeAPIKey(ctx context.Context, tenantID int64) (TenantResponse, error) {
	return s.setTenantAPIKey(ctx, tenantID, shared.GenerateRevokedKey())
}

func (s *Service) setTenantAPIKey(ctx context.Context, tenantID int64, apiKey string) (TenantResponse, error) {
	if err := s.repo.UpdateTenantAPIKey(ctx, tenantID, token.HashSecret(apiKey), shared.APIKeyPrefix(apiKey)); err != nil {
		return TenantResponse{}, fmt.Errorf("failed to update api key: %w", err)
	}
	tenant, err := s.repo.FindTenantByID(ctx, tenantID)
	if err != nil {
		return TenantResponse{}, fmt.Errorf("failed to load tenant: %w", err)
	}
	return toTenantResponse(tenant), nil
}

func toTenantResponse(tenant shared.TenantRecord) TenantResponse {
	return TenantResponse{
		ID:           tenant.ID,
		Name:         tenant.Name,
		Active:       tenant.Active,
		APIKeyPrefix: tenant.APIKeyPrefix,
		CreatedAtMs:  tenant.CreatedAt.UnixMilli(),
	}
}

func (s *Service) DeactivateTenant(ctx context.Context, tenantID int64) (TenantResponse, error) {
	if err := s.repo.DeactivateTenant(ctx, tenantID); err != nil {
		return TenantResponse{}, fmt.Errorf("failed to update tenant status: %w", err)
	}
	tenant, err := s.repo.FindTenantByID(ctx, tenantID)
	if err != nil {
		return TenantResponse{}, fmt.Errorf("failed to load tenant: %w", err)
	}
	return toTenantResponse(tenant), nil
}
