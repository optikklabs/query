package repository

import (
	"context"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/services/errors/models"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/errorgroups"
	"github.com/optikklabs/query/internal/shared/spanfilter"
	"github.com/optikklabs/query/internal/shared/timebucket"
)

// Error groups are always read from the error spans themselves, so span- and
// root-level predicates both apply to the same row — no trace-level CTE.
const errorSpanScan = `FROM optikk.error_events
		PREWHERE tenant_id = @tenantID AND timestamp >= @start AND timestamp < @end AND ` + errorgroups.Predicate + `
		WHERE 1=1`

func errorSpanWhere(f spanfilter.Filters) (string, []any) {
	c := spanfilter.BuildClauses(f)
	scan := errorSpanScan
	for _, attr := range f.Attributes {
		if _, promoted := spanfilter.PromotedColumn(attr.Key); promoted {
			scan = strings.Replace(scan, "optikk.error_events", "optikk.spans", 1)
			break
		}
	}
	return scan + c.Resource + c.Span + c.Root, c.Args
}

func (r *Repository) ExplorerGroupRows(ctx context.Context, req models.GroupsRequest, limit int, cur *models.ErrorGroupsCursor) ([]models.RawErrorGroupRow, error) {
	scan, args := errorSpanWhere(req.Filters)

	var having string
	if cur != nil {
		having = `HAVING (error_count < @cursorCount OR (error_count = @cursorCount AND error_group_id > @cursorID))`
		args = append(args,
			clickhouse.Named("cursorCount", cur.ErrorCount),
			clickhouse.Named("cursorID", cur.GroupID),
		)
	}
	args = append(args, clickhouse.Named("pgLimit", uint64(limit)))

	query := `
		SELECT error_group_id           AS error_group_id,
		       service                  AS service,
		       name                     AS operation_name,
		       toUInt16OrNull(argMax(response_status_code, (timestamp, span_id))) AS http_status_code,
		       count()                  AS error_count,
		       max(timestamp)           AS last_occurrence,
		       min(timestamp)           AS first_occurrence,
		       -- Aliased away from the column name: a status_message alias
		       -- shadows the column for the message filter in WHERE.
		       argMax(status_message, (timestamp, span_id)) AS error_message,
		       argMax(trace_id, (timestamp, span_id))       AS sample_trace_id
		` + scan + `
		GROUP BY error_group_id, service, name, http_status_bucket
		` + having + `
		ORDER BY error_count DESC, error_group_id ASC
		LIMIT @pgLimit`

	var rows []models.RawErrorGroupRow
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "errors.ExplorerGroups", &rows, query, args...)
	return rows, err
}

func (r *Repository) ExplorerFacetRows(ctx context.Context, req models.FacetsRequest) ([]models.RawFacetDimRow, error) {
	scan, args := errorSpanWhere(req.Filters)

	query := `
		SELECT multiIf(
		           grouping(service) = 0,              'service',
		           grouping(name) = 0,                 'operation',
		           grouping(response_status_code) = 0, 'httpStatus',
		           grouping(exception_type) = 0,       'exceptionType',
		           ''
		       ) AS dim,
		       multiIf(
		           grouping(service) = 0,              service,
		           grouping(name) = 0,                 name,
		           grouping(response_status_code) = 0, response_status_code,
		           grouping(exception_type) = 0,       exception_type,
		           ''
		       ) AS value,
		       count() AS cnt
		` + scan + `
		GROUP BY GROUPING SETS ((service), (name), (response_status_code), (exception_type))
		HAVING value != ''
		ORDER BY dim, cnt DESC, value ASC
		LIMIT 20 BY dim`

	var rows []models.RawFacetDimRow
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "errors.ExplorerFacets", &rows, query, args...)
	return rows, err
}

// ExplorerSummaryRow aggregates over groups, not spans, so "active"/"new"
// issue counts are exact for the range instead of a sample of the first page.
func (r *Repository) ExplorerSummaryRow(ctx context.Context, req models.OverviewRequest, newSinceMs int64) (models.RawSummaryRow, error) {
	scan, args := errorSpanWhere(req.Filters)
	args = append(args, chargs.Millis("newSince", newSinceMs))

	query := `
		SELECT sum(cnt)                        AS total_errors,
		       count()                         AS active_issues,
		       countIf(first_occ >= @newSince AND error_group_id NOT IN (SELECT error_group_id FROM optikk.error_events PREWHERE tenant_id=@tenantID AND timestamp < @newSince AND timestamp >= @end - INTERVAL 15 DAY)) AS new_issues,
		       uniqExact(service_any)          AS services_affected
		FROM (
		    -- Do not alias this aggregate back to service: ClickHouse expands
		    -- SELECT aliases in WHERE and can turn a service filter into an
		    -- illegal aggregate predicate.
		    SELECT error_group_id,min(service)   AS service_any,
		           count()        AS cnt,
		           min(timestamp) AS first_occ
		    ` + scan + `
		    GROUP BY error_group_id
		)`

	var row models.RawSummaryRow
	err := dbutil.QueryRowCH(dbutil.ExplorerCtx(ctx), r.db, "errors.ExplorerSummary", &row, query, args...)
	return row, err
}

func (r *Repository) ExplorerTrendRows(ctx context.Context, req models.OverviewRequest) ([]models.RawTrendRow, error) {
	scan, args := errorSpanWhere(req.Filters)

	query := `
		SELECT ` + timebucket.DisplayGrainSQL(req.EndMs-req.StartMs) + ` AS time_bucket,
		       count()                                                      AS errors
		` + scan + `
		GROUP BY time_bucket
		ORDER BY time_bucket ASC`

	var rows []models.RawTrendRow
	err := dbutil.SelectCH(dbutil.ExplorerCtx(ctx), r.db, "errors.ExplorerTrend", &rows, query, args...)
	return rows, err
}
