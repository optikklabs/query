package tenant

type IngestionEndpointsResponse struct {
	GRPC       string `json:"grpc"`
	HTTP       string `json:"http"`
	HeaderName string `json:"headerName"`
}

type TenantResponse struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Active       bool   `json:"active"`
	APIKey       string `json:"apiKey,omitempty"`
	APIKeyPrefix string `json:"apiKeyPrefix"`
	CreatedAtMs  int64  `json:"createdAtMs"`
}
