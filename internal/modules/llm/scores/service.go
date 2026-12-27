package scores

import (
	"context"
	"slices"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

var dataTypes = []string{"numeric", "boolean", "categorical"}

type Service struct {
	repo   *Repository
	writer ScoreWriter
}

func NewService(repo *Repository, writer ScoreWriter) *Service {
	return &Service{repo: repo, writer: writer}
}

func (s *Service) Create(ctx context.Context, tenantID int64, req CreateScoreRequest) error {
	switch {
	case req.TraceID == "" || req.Name == "":
		return errorcode.ValidationError{Msg: "traceId and name are required"}
	case !slices.Contains(dataTypes, req.DataType):
		return errorcode.ValidationError{Msg: "dataType must be numeric, boolean or categorical"}
	case req.DataType != "categorical" && req.Value == nil:
		return errorcode.ValidationError{Msg: "value is required for numeric/boolean scores"}
	}

	sc, err := s.repo.LookupTraceContext(ctx, tenantID, req.TraceID)
	if err != nil {
		return dbutil.NoRowsAs(err, errorcode.NotFoundError{Msg: "trace not found in the last 30 days"})
	}
	payload := scorePayload{
		TenantID:    uint32(tenantID),
		TraceID:     req.TraceID,
		SpanID:      req.SpanID,
		SessionID:   sc.SessionID,
		UserID:      sc.UserID,
		Service:     sc.Service,
		Environment: sc.Environment,
		Name:        req.Name,
		DataType:    req.DataType,
		StringValue: req.StringValue,
		Comment:     req.Comment,
	}
	if req.Value != nil {
		payload.Value = *req.Value
	}
	return s.writer.Write(ctx, payload)
}

func (s *Service) Summary(ctx context.Context, tenantID, startMs, endMs int64) (contracts.ItemsResponse[ScoreSummary], error) {
	rows, err := s.repo.Summary(ctx, tenantID, startMs, endMs)
	if err != nil {
		return contracts.ItemsResponse[ScoreSummary]{}, err
	}
	out := make([]ScoreSummary, len(rows))
	for i, r := range rows {
		out[i] = ScoreSummary(r)
	}
	return contracts.ItemsResponse[ScoreSummary]{Items: out}, nil
}
