package explorer

import (
	"context"
	"fmt"
	"strings"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/logs/shared"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

const (
	defaultQueryLimit   = 100
	maxQueryLimit       = 5000
	defaultSuggestLimit = 10
	maxSuggestLimit     = 50
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Query(ctx context.Context, req QueryRequest) (QueryResponse, error) {
	limit, err := filterutil.Limit(req.Limit, defaultQueryLimit, maxQueryLimit)
	if err != nil {
		return QueryResponse{}, err
	}
	cur, err := cursor.Decode[Cursor](req.Cursor)
	if err != nil {
		return QueryResponse{}, err
	}
	rows, err := s.repo.ListLogs(ctx, req.Filters, limit+1, cur)
	if err != nil {
		return QueryResponse{}, fmt.Errorf("logs.Query.list: %w", err)
	}
	rows, pageInfo := cursor.Paginate(rows, limit, func(r shared.LogRow) string {
		return cursor.Encode(Cursor{Timestamp: r.Timestamp, LogID: r.LogID})
	})
	return QueryResponse{Results: shared.MapLogs(rows), PageInfo: pageInfo}, nil
}

func (s *Service) Suggest(ctx context.Context, req SuggestRequest, tenantID int64) (contracts.ItemsResponse[Suggestion], error) {
	limit, err := filterutil.Limit(req.Limit, defaultSuggestLimit, maxSuggestLimit)
	if err != nil {
		return contracts.ItemsResponse[Suggestion]{}, err
	}
	var rows []Suggestion
	if strings.HasPrefix(req.Field, "@") {
		rows, err = s.repo.SuggestAttribute(ctx, tenantID, req.StartMs, req.EndMs, req.Field, req.Prefix, limit)
	} else {
		rows, err = s.repo.SuggestScalar(ctx, tenantID, req.StartMs, req.EndMs, req.Field, req.Prefix, limit)
	}
	if err != nil {
		return contracts.ItemsResponse[Suggestion]{}, fmt.Errorf("logs.Suggest: %w", err)
	}
	return contracts.ItemsResponse[Suggestion]{Items: rows}, nil
}
