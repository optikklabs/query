package service

import (
	"context"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/models"
	"github.com/optikklabs/query/internal/modules/logs/repository"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type Service struct {
	repo *repository.Repository
}

func NewService(repo *repository.Repository) *Service { return &Service{repo: repo} }

func IsSuggestableScalarField(field string) bool {
	return repository.IsSuggestableScalarField(field)
}

func (s *Service) GetByTraceID(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64, limit int) ([]models.Log, error) {
	rows, err := s.repo.FetchLogsByTrace(ctx, tenantID, traceID, startMs, endMs, limit)
	if err != nil {
		return nil, err
	}
	return models.MapLogs(rows), nil
}

func (s *Service) GetByID(ctx context.Context, tenantID int64, id string, startMs, endMs int64) (models.Log, error) {
	row, err := s.repo.GetByID(ctx, tenantID, id, startMs, endMs)
	if err != nil {
		return models.Log{}, dbutil.NoRowsAs(err, errorcode.NotFoundError{Msg: "log not found"})
	}
	return models.MapLog(row), nil
}
