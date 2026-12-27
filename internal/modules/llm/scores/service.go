package scores

import (
	"context"
	"math"
	"strings"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

func validateScore(dataType string, value *float64, label string) string {
	switch dataType {
	case "numeric", "boolean":
		if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
			return "a finite value is required"
		}
		if dataType == "boolean" && *value != 0 && *value != 1 {
			return "boolean scores require 0 or 1"
		}
	case "categorical":
		if label == "" || value != nil {
			return "categorical scores require stringValue and no numeric value"
		}
	default:
		return "dataType must be numeric, boolean or categorical"
	}
	return ""
}

type Service struct {
	repo   *Repository
	writer ScoreWriter
}

func NewService(repo *Repository, writer ScoreWriter) *Service {
	return &Service{repo: repo, writer: writer}
}

func (s *Service) Create(ctx context.Context, tenantID int64, req CreateScoreRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.TraceID = strings.TrimSpace(req.TraceID)
	req.StringValue = strings.TrimSpace(req.StringValue)
	if req.TraceID == "" || req.Name == "" {
		return errorcode.ValidationError{Msg: "traceId and name are required"}
	}
	if msg := validateScore(req.DataType, req.Value, req.StringValue); msg != "" {
		return errorcode.ValidationError{Msg: msg}
	}
	req.SpanID = strings.TrimSpace(req.SpanID)
	sc, err := s.repo.LookupTraceContext(ctx, tenantID, req.TraceID, req.SpanID)
	if err != nil {
		return dbutil.NoRowsAs(err, errorcode.NotFoundError{Msg: "trace or span not found in the last 30 days"})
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
		Value:       req.Value,
		StringValue: req.StringValue,
		Comment:     req.Comment,
	}

	return s.writer.Write(ctx, payload)
}

func (s *Service) Summary(ctx context.Context, tenantID, startMs, endMs int64) (contracts.ItemsResponse[ScoreSummary], error) {
	rows, err := s.repo.Summary(ctx, tenantID, startMs, endMs)
	if err != nil {
		return contracts.ItemsResponse[ScoreSummary]{}, err
	}
	return contracts.ItemsResponse[ScoreSummary]{Items: summarize(rows)}, nil
}

// Rows are ordered by name, type and category. Only categories have multiple rows per group.
func summarize(rows []summaryRow) []ScoreSummary {
	out := make([]ScoreSummary, 0, len(rows))
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].Name != r.Name || out[len(out)-1].DataType != r.DataType {
			out = append(out, ScoreSummary{Name: r.Name, DataType: r.DataType})
		}
		score := &out[len(out)-1]
		score.Count += r.Count
		switch r.DataType {
		case "numeric":
			score.Mean = &r.Mean
		case "boolean":
			score.TrueRate = &r.Mean
		case "categorical":
			if score.Categories == nil {
				score.Categories = make(map[string]uint64)
			}
			score.Categories[r.Category] = r.Count
		}
	}
	return out
}
