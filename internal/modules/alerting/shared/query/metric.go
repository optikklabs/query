package query

import (
	"context"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/shared/metricquery"
)

type MetricBackend struct {
	db clickhouse.Conn
}

func NewMetricBackend(db clickhouse.Conn) *MetricBackend { return &MetricBackend{db: db} }

// Both the chart and evaluation use the explorer's type, reset and histogram rules.
func (b *MetricBackend) points(ctx context.Context, m models.MonitorRow, start, end int64, scalar bool) ([]Point, error) {
	q := m.Query.Metric
	if q == nil {
		return nil, errMissingQuery(m)
	}
	kinds, err := metricquery.ResolveMetricKinds(ctx, b.db, m.TenantID, start, end, []string{q.Metric})
	if err != nil {
		return nil, err
	}
	kind, ok := kinds[q.Metric]
	if !ok {
		return nil, nil
	}
	cumulative, hist, err := kind.Resolve(q.Aggregation)
	if err != nil {
		return nil, err
	}
	f := metricquery.Filters{
		TenantID: m.TenantID, MetricName: q.Metric, StartMs: start, EndMs: end,
		Aggregation: q.Aggregation, Cumulative: cumulative, Histogram: hist, Scalar: scalar,
	}
	for _, tag := range m.Scope.Tags {
		f.Tags = append(f.Tags, metricquery.TagFilter{Key: strings.TrimSpace(tag.Key), Operator: metricquery.OpEq, Values: []string{strings.TrimSpace(tag.Value)}})
	}
	if scalar {
		f.Step = "1m"
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if err := f.PrepareWindow(time.Now()); err != nil {
		return nil, err
	}
	rows, err := metricquery.QuerySeries(ctx, b.db, f)
	if err != nil {
		return nil, err
	}
	points := make([]Point, 0, len(rows))
	for _, r := range rows {
		if r.Value != nil {
			points = append(points, Point{TimeBucketMs: r.BucketAt.UnixMilli(), Value: *r.Value})
		}
	}
	return points, nil
}

func (b *MetricBackend) Scalar(ctx context.Context, m models.MonitorRow, now time.Time) (ScalarResult, error) {
	if m.Query.Metric == nil {
		return ScalarResult{}, errMissingQuery(m)
	}
	start, end := completeWindow(now, int64(m.Query.Metric.WindowSec), 60)
	points, err := b.points(ctx, m, start, end, true)
	if err != nil || len(points) == 0 {
		return ScalarResult{}, err
	}
	return ScalarResult{Value: points[0].Value, HasData: true}, nil
}

func (b *MetricBackend) Series(ctx context.Context, m models.MonitorRow, windowMs int64, now time.Time) ([]Point, error) {
	return b.points(ctx, m, now.UnixMilli()-windowMs, now.UnixMilli(), false)
}
