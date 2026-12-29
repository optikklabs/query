package explorer

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/chargs"
)

const (
	AttrTopic         = "attributes['messaging.destination.name']"
	AttrConsumerGroup = "attributes['messaging.consumer.group.name']"
)

type Repository struct {
	db clickhouse.Conn
}

func NewRepository(db clickhouse.Conn) *Repository { return &Repository{db: db} }

// buildFilterArgs binds the window and metric names, plus an optional
// equality filter on attrExpr when value is set.
func buildFilterArgs(tenantID, startMs, endMs int64, metricNames []string, attrExpr, value string) (string, []any) {
	args := chargs.WithMetricNames(chargs.RangeArgs(tenantID, startMs, endMs), metricNames)
	if value == "" {
		return "", args
	}
	return "AND " + attrExpr + " = @filterVal", append(args, clickhouse.Named("filterVal", value))
}

var topicThroughputMetrics = []string{
	"kafka.consumer.bytes_consumed_rate",
	"kafka.consumer.bytes_consumed_total",
	"kafka.consumer.records_consumed_rate",
	"kafka.consumer.records_consumed_total",
}

func (r *Repository) QueryTopicThroughput(ctx context.Context, tenantID, startMs, endMs int64, topic string) ([]TopicThroughputRow, error) {
	extraWhere, args := buildFilterArgs(tenantID, startMs, endMs, topicThroughputMetrics, AttrTopic, topic)
	query := `
		SELECT
		    ` + AttrTopic + ` AS topic,
		    avgIf(value,
		          metric_name = 'kafka.consumer.bytes_consumed_rate')     AS bytes_per_sec,
		    maxIf(value,
		          metric_name = 'kafka.consumer.bytes_consumed_total')    AS bytes_total,
		    avgIf(value,
		          metric_name = 'kafka.consumer.records_consumed_rate')   AS records_per_sec,
		    maxIf(value,
		          metric_name = 'kafka.consumer.records_consumed_total')  AS records_total
		FROM optikk.metrics
		PREWHERE tenant_id   = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end
		WHERE ` + AttrTopic + ` != '' ` + extraWhere + `
		GROUP BY topic
		ORDER BY bytes_per_sec DESC, topic ASC
		LIMIT 200`
	rows := make([]TopicThroughputRow, 0)
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "kafka.QueryTopicThroughput", &rows, query, args...)
	return rows, err
}

var groupPartitionMetrics = []string{"kafka.consumer_group.lag", "kafka.consumer_group.members"}

func (r *Repository) QueryGroupPartitions(ctx context.Context, tenantID, startMs, endMs int64, group string) ([]GroupPartitionsRow, error) {
	extraWhere, args := buildFilterArgs(tenantID, startMs, endMs, groupPartitionMetrics, AttrConsumerGroup, group)
	query := `
		SELECT
		    ` + AttrConsumerGroup + ` AS consumer_group,
		    toFloat64(countDistinctIf(fingerprint, metric_name = 'kafka.consumer_group.lag')) AS assigned_partitions,
		    countDistinctIf(` + AttrTopic + `, ` + AttrTopic + ` != '' AND metric_name = 'kafka.consumer_group.lag') AS topic_count,
		    argMaxIf(value, (timestamp,fingerprint), metric_name = 'kafka.consumer_group.members') AS members
		FROM optikk.metrics
		PREWHERE tenant_id   = @tenantID
		     AND metric_name IN @metricNames
		     AND timestamp >= @start AND timestamp < @end
		WHERE ` + AttrConsumerGroup + ` != '' ` + extraWhere + `
		GROUP BY consumer_group
		ORDER BY assigned_partitions DESC, consumer_group ASC
		LIMIT 200`
	rows := make([]GroupPartitionsRow, 0)
	err := dbutil.SelectCH(dbutil.OverviewCtx(ctx), r.db, "kafka.QueryGroupPartitions", &rows, query, args...)
	return rows, err
}
