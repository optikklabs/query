package logdetail

import (
	"context"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetByID(ctx context.Context, tenantID int64, id string, startMs, endMs int64) (shared.Log, error) {
	row, err := s.repo.GetByID(ctx, tenantID, id, startMs, endMs)
	if err != nil {
		return shared.Log{}, dbutil.NoRowsAs(err, errorcode.NotFoundError{Msg: "log not found"})
	}
	return shared.MapLog(row), nil
}
