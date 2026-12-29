package explorer

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/shared/metrics"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetDatastoreSystems(ctx context.Context, tenantID, startMs, endMs int64) ([]DatastoreSystemRow, error) {
	var (
		spanRows []SystemSummaryRaw
		conns    map[string]int64
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		rows, err := s.repo.GetSystemSummariesRaw(gctx, tenantID, startMs, endMs)
		if err != nil {
			return err
		}
		spanRows = rows
		return nil
	})
	g.Go(func() error {
		c, err := s.repo.GetActiveConnectionsBySystem(gctx, tenantID, startMs, endMs)
		if err != nil {
			return err
		}
		conns = c
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return mapDatastoreSystems(spanRows, conns), nil
}

func mapDatastoreSystems(spanRows []SystemSummaryRaw, conns map[string]int64) []DatastoreSystemRow {
	rows := make([]DatastoreSystemRow, 0, len(spanRows))
	seen := make(map[string]struct{}, len(spanRows))
	for _, r := range spanRows {
		queryCount := int64(r.QueryCount)
		errorCount := int64(r.ErrorCount)
		seen[r.DBSystem] = struct{}{}
		rows = append(rows, DatastoreSystemRow{
			System:            r.DBSystem,
			Category:          datastoreCategory(r.DBSystem),
			QueryCount:        queryCount,
			AvgMs:             r.AvgLatencyMs,
			P95Ms:             r.P95Ms,
			ErrorRate:         metrics.Percentage(errorCount, queryCount),
			ActiveConnections: conns[r.DBSystem],
			Region:            r.Region,
			LastSeenMs:        r.LastSeen.UnixMilli(),
		})
	}

	for system, active := range conns {
		if _, ok := seen[system]; ok {
			continue
		}
		rows = append(rows, DatastoreSystemRow{
			System:            system,
			Category:          datastoreCategory(system),
			ActiveConnections: active,
		})
	}

	slices.SortFunc(rows, func(a, b DatastoreSystemRow) int {
		return cmp.Or(cmp.Compare(b.QueryCount, a.QueryCount), strings.Compare(a.System, b.System))
	})
	return rows
}

func datastoreCategory(system string) string {
	if strings.EqualFold(strings.TrimSpace(system), "redis") {
		return "redis"
	}
	return "database"
}
