package tracedetail

import (
	"context"
	"database/sql"
	"errors"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/nullable"
)

const (
	spanListLimit  = 5000
	errorSpanLimit = 1000
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetTraceDetail(ctx context.Context, tenantID int64, traceID string, startMs, endMs int64) (*TraceDetail, error) {
	var (
		summaryRow *TraceSummaryRow
		rows       []TraceSpanRow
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

func buildTraceDetail(summaryRow *TraceSummaryRow, rows []TraceSpanRow) *TraceDetail {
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

func foldTraceSummary(res TraceSummaryRow) TraceSummary {
	return TraceSummary{
		TraceID:        res.TraceID,
		StartMs:        res.StartTime.UnixMilli(),
		EndMs:          res.EndTime.UnixMilli(),
		DurationMs:     float64(res.EndTime.Sub(res.StartTime).Nanoseconds()) / 1_000_000,
		RootService:    res.RootService,
		RootOperation:  res.RootOperation,
		RootStatus:     res.RootStatus,
		RootHTTPMethod: res.RootHTTPMethod,
		RootHTTPStatus: res.RootHTTPStatus,
		SpanCount:      uint32(res.SpanCount),
		HasError:       res.HasError,
		ErrorCount:     uint32(res.ErrorCount),
		ServiceSet:     nullable.OrEmpty(res.ServiceSet),
		RootMissing:    res.RootMissing,
	}
}

func toSpanListItems(rows []TraceSpanRow) []SpanListItem {
	items := make([]SpanListItem, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		items = append(items, SpanListItem{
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

func filterErrorRows(rows []TraceSpanRow, limit int) []TraceSpanRow {
	out := []TraceSpanRow{}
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
