package tracelogs

import (
	"context"

	"github.com/optikklabs/query/internal/modules/logs/shared"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetByTraceID(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64, limit int) ([]shared.Log, error) {
	rows, err := s.repo.FetchLogsByTrace(ctx, tenantID, traceID, startMs, endMs, limit)
	if err != nil {
		return nil, err
	}
	return shared.MapLogs(rows), nil
}
