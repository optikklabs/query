package topology

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/spanstats"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

func clientsQuery(startMs, endMs int64) string {
	return `
		SELECT DISTINCT service
		FROM ` + timebucket.SpanStatsRollup(startMs, endMs) + `
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end AND service != ''
		WHERE messaging_system = 'kafka' AND messaging_destination != ''
		ORDER BY service
		LIMIT 200`
}

// EdgeRow is one (service, kind, topic, group) edge, or with IsNode one
// (service, kind, group) node merged over all its topics.
type EdgeRow struct {
	IsNode        bool      `ch:"is_node"`
	Service       string    `ch:"service"`
	Kind          string    `ch:"kind"`
	Topic         string    `ch:"topic"`
	ConsumerGroup string    `ch:"consumer_group"`
	CallCount     uint64    `ch:"call_count"`
	ErrorCount    uint64    `ch:"error_count"`
	QS            []float64 `ch:"qs"`
}

func (r *Repository) QueryClients(ctx context.Context, tenantID, startMs, endMs int64) ([]string, error) {
	query := clientsQuery(startMs, endMs)
	var rows []struct {
		Service string `ch:"service"`
	}
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "kafka.QueryClients", &rows, query, chargs.RangeArgs(tenantID, startMs, endMs)...); err != nil {
		return nil, err
	}
	clients := make([]string, len(rows))
	for i, row := range rows {
		clients[i] = row.Service
	}
	return clients, nil
}

// Topic scoping is applied in Go: keep every edge on a topic that services
// touch. Node rows pass through; the graph keeps those it has edges for.
func (r *Repository) QueryEdges(ctx context.Context, tenantID, startMs, endMs int64, services []string) ([]EdgeRow, error) {
	query := edgesQuery(timebucket.SpanStatsRollup(startMs, endMs))
	var rows []EdgeRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "kafka.QueryEdges", &rows, query,
		chargs.RangeArgs(tenantID, startMs, endMs)...); err != nil {
		return nil, err
	}
	return scopeEdgesToTopics(rows, services), nil
}

func edgeNodeKey(row EdgeRow) string { return row.Service + "|" + row.Kind + "|" + row.ConsumerGroup }

func scopeEdgesToTopics(rows []EdgeRow, services []string) []EdgeRow {
	inScope := make(map[string]struct{}, len(services))
	for _, s := range services {
		inScope[s] = struct{}{}
	}
	topics := map[string]struct{}{}
	for _, row := range rows {
		if _, ok := inScope[row.Service]; ok && !row.IsNode {
			topics[row.Topic] = struct{}{}
		}
	}
	activeNodes := map[string]struct{}{}
	out := make([]EdgeRow, 0, len(rows))
	for _, row := range rows {
		if _, ok := topics[row.Topic]; ok && !row.IsNode {
			out = append(out, row)
			activeNodes[edgeNodeKey(row)] = struct{}{}
		}
	}
	for _, row := range rows {
		if row.IsNode {
			if _, ok := activeNodes[edgeNodeKey(row)]; ok {
				out = append(out, row)
			}
		}
	}
	return out
}

func edgesQuery(rollupTable string) string {
	return `
		SELECT toBool(grouping(topic))                           AS is_node,
		       service                                           AS service,
		       kind_string                                       AS kind,
		       messaging_destination                             AS topic,
		       messaging_consumer_group                          AS consumer_group,
		       sum(request_count)                                AS call_count,
		       sumIf(request_count, ` + spanstats.ErrorPred + `) AS error_count,
		       quantilesTDigestMerge(0.5, 0.95, 0.99)(latency_state) AS qs
		FROM ` + rollupTable + `
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start AND timestamp < @end
		     AND service != ''
		WHERE messaging_system = 'kafka'
		  AND messaging_destination != ''
		  AND kind_string IN ('PRODUCER', 'CONSUMER')
		GROUP BY GROUPING SETS ((service, kind, topic, consumer_group), (service, kind, consumer_group))
		ORDER BY call_count DESC, service ASC, topic ASC, consumer_group ASC`
}
