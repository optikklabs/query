package facets

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/logs/shared"
)

const facetTopN = 50

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

type DimRow struct {
	Dim   string `ch:"dim"`
	Value string `ch:"value"`
	Count uint64 `ch:"cnt"`
}

func (r *Repository) Facets(ctx context.Context, f shared.Filters) ([]DimRow, error) {
	const columns = "severity_text, service, host, pod, environment"
	source, args := shared.AggregateSource(f, columns, columns, columns)
	args = append(args, clickhouse.Named("facetLimit", uint64(facetTopN)))
	query := `SELECT
			multiIf(
				grouping(severity_text) = 0, 'severity',
				grouping(service) = 0, 'service',
				grouping(host) = 0, 'host',
				grouping(pod) = 0, 'pod',
				grouping(environment) = 0, 'environment',
				''
			) AS dim,
			multiIf(
				grouping(severity_text) = 0, severity_text,
				grouping(service) = 0, service,
				grouping(host) = 0, host,
				grouping(pod) = 0, pod,
				grouping(environment) = 0, environment,
				''
			) AS value,
			sum(log_count) AS cnt
		FROM ` + source + `
		GROUP BY GROUPING SETS (
			(severity_text), (service), (host), (pod), (environment)
		)
		HAVING value != ''
		ORDER BY dim, cnt DESC, value ASC
		LIMIT @facetLimit BY dim`

	var rows []DimRow
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "logsFacets.Compute", &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}
