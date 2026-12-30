package core

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/metricquery"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListMetricNames(ctx context.Context, tenantID, startMs, endMs int64, search string, limit int) ([]metricquery.Kind, error) {
	query := `
		SELECT metric_name,
		       argMax(metric_type, (timestamp, fingerprint))  AS metric_type,
		       argMax(unit, (timestamp, fingerprint))         AS unit,
		       argMax(description, (timestamp, fingerprint))  AS description,
		       argMax(temporality, (timestamp, fingerprint))  AS temporality,
		       argMax(is_monotonic, (timestamp, fingerprint)) AS is_monotonic,
 uniqExact((ms.temporality,ms.is_monotonic,ms.metric_type,ms.unit)) AS variants
		FROM optikk.metrics_series AS ms
		PREWHERE tenant_id = @tenantID
		     AND timestamp >= @start - INTERVAL 6 HOUR AND timestamp < @end + INTERVAL 6 HOUR
		WHERE metric_name ILIKE @search
		GROUP BY metric_name
		ORDER BY metric_name = @exact DESC,metric_name
		LIMIT @limit`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("exact", search),
		clickhouse.Named("search", filterutil.LikeSubstringPattern(search)),
		clickhouse.Named("limit", limit),
	)
	var rows []metricquery.Kind
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "metrics.ListMetricNames", &rows, query, args...)
	return rows, err
}

type tagValueDTO struct {
	TagValue string `ch:"tag_value"`
	Count    uint64 `ch:"count"`
}

type tagKeyDTO struct {
	TagKey string `ch:"tag_key"`
}

func (r *Repository) listTagValues(ctx context.Context, tenantID, startMs, endMs int64, metricName, col, op string) ([]tagValueDTO, error) {
	query := `
		SELECT ` + col + ` AS tag_value,
		       uniqExact(fingerprint) AS count
		FROM optikk.metrics_series
		PREWHERE tenant_id     = @tenantID
		     AND timestamp >= @start - INTERVAL 6 HOUR AND timestamp < @end + INTERVAL 6 HOUR
		     AND metric_name = @metricName
		WHERE ` + col + ` != ''
		GROUP BY tag_value
		ORDER BY count DESC, tag_value ASC
		LIMIT 100`
	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("metricName", metricName),
	)
	var rows []tagValueDTO
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, op, &rows, query, args...)
	return rows, err
}

func (r *Repository) ListResourceTagValues(ctx context.Context, tenantID, startMs, endMs int64, metricName, canonical string) ([]tagValueDTO, error) {
	col := seriesResourceColumn(canonical)
	if col == "" {
		return nil, nil
	}
	return r.listTagValues(ctx, tenantID, startMs, endMs, metricName, col, "metrics.ListResourceTagValues")
}

func (r *Repository) ListAttributeTagValues(ctx context.Context, tenantID, startMs, endMs int64, metricName, tagKey string) ([]tagValueDTO, error) {
	return r.listTagValues(ctx, tenantID, startMs, endMs, metricName, metricquery.AttrColumn(tagKey), "metrics.ListAttributeTagValues")
}

func (r *Repository) ListMetricTagKeys(ctx context.Context, tenantID, startMs, endMs int64, metricName string) ([]string, error) {
	query := `
		SELECT DISTINCT arrayJoin(mapKeys(attributes)) AS tag_key
		FROM optikk.metrics_series
		PREWHERE tenant_id     = @tenantID
		     AND timestamp >= @start - INTERVAL 6 HOUR AND timestamp < @end + INTERVAL 6 HOUR
		     AND metric_name = @metricName
		ORDER BY tag_key
		LIMIT 200`

	args := append(chargs.RangeArgs(tenantID, startMs, endMs),
		clickhouse.Named("metricName", metricName),
	)
	var rows []tagKeyDTO
	if err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "metrics.ListMetricTagKeys", &rows, query, args...); err != nil {
		return nil, err
	}
	keys := make([]string, len(rows))
	for i, row := range rows {
		keys[i] = row.TagKey
	}
	return keys, nil
}

var seriesResourceKeys = map[string]string{
	"k8s_node": "k8s.node.name", "cloud_provider": "cloud.provider",
	"cloud_account": "cloud.account.id", "cloud_region": "cloud.region",
	"cloud_platform": "cloud.platform",
}

func seriesResourceColumn(canonical string) string {
	if key := seriesResourceKeys[canonical]; key != "" {
		return "resource_attributes['" + key + "']"
	}
	return canonical
}
