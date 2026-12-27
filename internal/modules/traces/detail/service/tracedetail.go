package service

import (
	"context"
	"database/sql"
	"errors"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/modules/traces/detail/models"
	"github.com/optikklabs/query/internal/modules/traces/detail/repository"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/topology"
)

const (
	// spanListLimit preserves the old /spans and /critical-path caps.
	spanListLimit = 5000
	// errorSpanLimit preserves the old /error-path and /errors caps.
	errorSpanLimit = 1000
)

// TraceDetail is the consolidated trace-detail response: summary plus the
// span list and every view derived from it.
type TraceDetail struct {
	Summary      *models.TraceSummary      `json:"summary"`
	Spans        []models.SpanListItem     `json:"spans"`
	CriticalPath []models.CriticalPathSpan `json:"criticalPath"`
	ErrorPath    []models.ErrorPathSpan    `json:"errorPath"`
	ServiceMap   topology.TopologyResponse `json:"serviceMap"`
	Errors       []models.TraceErrorGroup  `json:"errors"`
}

// GetTraceDetail fetches the trace once (uncapped summary aggregate plus a
// capped span scan) and derives all detail views in memory. Returns
// NotFoundError when no spans exist in the selected range.
func (s *Service) GetTraceDetail(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64) (*TraceDetail, error) {
	var (
		summaryRow *repository.TraceSummaryRow
		rows       []repository.TraceSpanRow
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		row, err := s.repo.GetTraceSummary(gctx, tenantID, traceID, startMs, endMs)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return errorcode.NotFoundError{Msg: "trace not found"}
		case err != nil:
			return err
		default:
			summaryRow = &row
		}
		return nil
	})
	g.Go(func() error {
		var err error
		rows, err = s.repo.ListTraceSpanRows(gctx, tenantID, traceID, startMs, endMs)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if summaryRow == nil || len(rows) == 0 {
		return nil, errorcode.NotFoundError{Msg: "trace not found"}
	}
	return buildTraceDetail(summaryRow, rows), nil
}

func buildTraceDetail(summaryRow *repository.TraceSummaryRow, rows []repository.TraceSpanRow) *TraceDetail {
	listRows := rows[:min(len(rows), spanListLimit)]
	errorRows := filterErrorRows(rows, errorSpanLimit)

	detail := &TraceDetail{
		Spans:        toSpanListItems(listRows),
		CriticalPath: buildCriticalPath(listRows),
		ErrorPath:    buildErrorPath(errorRows),
		ServiceMap:   buildServiceMap(rows),
		Errors:       groupErrors(errorRows),
	}
	if summaryRow != nil {
		summary := foldTraceSummary(*summaryRow)
		summary.Truncated = summaryRow.SpanCount > uint64(len(detail.Spans))
		detail.Summary = &summary
	}
	return detail
}

func toSpanListItems(rows []repository.TraceSpanRow) []models.SpanListItem {
	items := make([]models.SpanListItem, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		items = append(items, models.SpanListItem{
			SpanID:        r.SpanID,
			ParentSpanID:  r.ParentSpanID,
			TraceID:       r.TraceID,
			ServiceName:   r.ServiceName,
			OperationName: r.OperationName,
			KindString:    r.KindString,
			StatusCode:    r.StatusCode,
			StatusMessage: r.StatusMessage,
			HTTPMethod:    r.HTTPMethod,
			HTTPStatus:    r.HTTPStatusCode,
			HasError:      r.HasError,
			DurationMs:    r.DurationMs(),
			Timestamp:     r.Timestamp,
			StartMs:       r.Timestamp.UnixMilli(),
			StartOffsetMs: float64(r.Timestamp.Sub(rows[0].Timestamp)) / 1e6,
		})
	}
	return items
}

func filterErrorRows(rows []repository.TraceSpanRow, limit int) []repository.TraceSpanRow {
	out := []repository.TraceSpanRow{}
	for i := range rows {
		if rows[i].HasError {
			out = append(out, rows[i])
			if len(out) == limit {
				break
			}
		}
	}
	return out
}
