package users

import (
	"context"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

const lowScoreThreshold = 0.6

const (
	defaultQueryLimit = 50
	maxQueryLimit     = 200
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Overview(ctx context.Context, tenantID, startMs, endMs int64) (UsersOverviewResponse, error) {
	ov, err := s.repo.Overview(ctx, tenantID, startMs, endMs)
	if err != nil {
		return UsersOverviewResponse{}, err
	}
	lowScore, err := s.repo.LowScoreUserCount(ctx, tenantID, startMs, endMs, lowScoreThreshold)
	if err != nil {
		return UsersOverviewResponse{}, err
	}
	resp := UsersOverviewResponse{ActiveUsers: ov.ActiveUsers, LowScoreUsers: lowScore}
	if ov.ActiveUsers > 0 {
		if ov.Cost != nil {
			resp.AvgCostPerUser = new(*ov.Cost / float64(ov.ActiveUsers))
		}
		resp.AvgTracesPerUser = float64(ov.Traces) / float64(ov.ActiveUsers)
	}
	return resp, nil
}

func (s *Service) Query(ctx context.Context, tenantID int64, req UsersQueryRequest) (contracts.ItemsResponse[User], error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return contracts.ItemsResponse[User]{}, err
	}
	limit, err := filterutil.Limit(req.Limit, defaultQueryLimit, maxQueryLimit)
	if err != nil {
		return contracts.ItemsResponse[User]{}, err
	}
	rows, err := s.repo.TopUsers(ctx, tenantID, req.StartMs, req.EndMs, limit)
	if err != nil {
		return contracts.ItemsResponse[User]{}, err
	}
	if len(rows) == 0 {
		return contracts.ItemsResponse[User]{Items: []User{}}, nil
	}
	userIDs := make([]string, len(rows))
	for i, r := range rows {
		userIDs[i] = r.UserID
	}
	meanByUser, err := s.repo.MeanScoreByUser(ctx, tenantID, req.StartMs, req.EndMs, userIDs)
	if err != nil {
		return contracts.ItemsResponse[User]{}, err
	}
	users := make([]User, len(rows))
	for i, r := range rows {
		users[i] = User{
			UserID:     r.UserID,
			TopService: r.TopService,
			Traces:     r.Traces,
			Tokens:     r.Tokens,
			Cost:       r.Cost,
			AvgScore:   meanByUser[r.UserID],
			LastSeenMs: r.LastSeen.UnixMilli(),
		}
	}
	return contracts.ItemsResponse[User]{Items: users}, nil
}
