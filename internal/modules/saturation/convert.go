package saturation

import (
	saturationv1 "github.com/optikklabs/proto/gen/go/optikk/query/saturation/v1"
	"github.com/optikklabs/query/internal/infra/grpcutil"
	dbexp "github.com/optikklabs/query/internal/modules/saturation/database/explorer"
	dblat "github.com/optikklabs/query/internal/modules/saturation/database/latency"
	dbdet "github.com/optikklabs/query/internal/modules/saturation/database/querydetail"
	dbpat "github.com/optikklabs/query/internal/modules/saturation/database/queryexplorer"
	dbperf "github.com/optikklabs/query/internal/modules/saturation/database/queryperformance"
	kafkaexp "github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	kafkatopo "github.com/optikklabs/query/internal/modules/saturation/kafka/topology"
)

func toProtoDatastoreSystems(rows []dbexp.DatastoreSystemRow) *saturationv1.DatastoreSystemsResponse {
	items := make([]*saturationv1.DatastoreSystem, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.DatastoreSystem{
			System:            r.System,
			Category:          r.Category,
			QueryCount:        r.QueryCount,
			AvgMs:             r.AvgMs,
			P95Ms:             r.P95Ms,
			ErrorRate:         r.ErrorRate,
			ActiveConnections: r.ActiveConnections,
			LastSeenMs:        r.LastSeenMs,
		}
	}
	return &saturationv1.DatastoreSystemsResponse{Items: items}
}

func toProtoDBLatency(rows []dblat.LatencyTimeSeries) *saturationv1.DBLatencyBySystemResponse {
	items := make([]*saturationv1.DBLatencyTimeSeries, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.DBLatencyTimeSeries{
			TimeBucketMs: r.TimeBucketMs, GroupBy: r.GroupBy, P50Ms: r.P50Ms, P95Ms: r.P95Ms, P99Ms: r.P99Ms,
		}
	}
	return &saturationv1.DBLatencyBySystemResponse{Items: items}
}

func toProtoDBQueries(resp dbpat.QueryPatternsPage) *saturationv1.QueryDBQueriesResponse {
	results := make([]*saturationv1.SlowQueryPattern, len(resp.Results))
	for i, r := range resp.Results {
		results[i] = &saturationv1.SlowQueryPattern{
			QueryHash: r.QueryHash, QueryText: r.QueryText, DbSystem: r.DBSystem, CollectionName: r.CollectionName,
			P50Ms: r.P50Ms, P95Ms: r.P95Ms, P99Ms: r.P99Ms, CallCount: r.CallCount, ErrorCount: r.ErrorCount,
		}
	}
	return &saturationv1.QueryDBQueriesResponse{Results: results, PageInfo: grpcutil.PageInfoToProto(resp.PageInfo)}
}

func toProtoDBCatalogue(resp dbperf.QueryPerformanceCatalogue) *saturationv1.DBQueryCatalogueResponse {
	cols := make([]*saturationv1.DBQueryCollection, len(resp.Collections))
	for i, c := range resp.Collections {
		cols[i] = &saturationv1.DBQueryCollection{
			Name: c.Name, QueryCount: c.QueryCount, CallCount: c.CallCount, P95Ms: c.P95Ms, P99Ms: c.P99Ms,
		}
	}
	queries := make([]*saturationv1.DBQueryOption, len(resp.Queries))
	for i, q := range resp.Queries {
		queries[i] = &saturationv1.DBQueryOption{
			QueryHash: q.QueryHash, QueryLabel: q.QueryLabel, CollectionName: q.CollectionName,
			CallCount: q.CallCount, P95Ms: q.P95Ms, P99Ms: q.P99Ms,
		}
	}
	return &saturationv1.DBQueryCatalogueResponse{
		Collections: cols, Queries: queries, TotalQueries: resp.TotalQueries, Truncated: resp.Truncated,
	}
}

func toProtoDBSeries(resp dbperf.QueryPerformanceResponse) *saturationv1.DBQuerySeriesResponse {
	series := make([]*saturationv1.DBQueryPerfSeries, len(resp.Series))
	for i, sr := range resp.Series {
		pts := make([]*saturationv1.DBQueryPerfPoint, len(sr.Points))
		for j, p := range sr.Points {
			pts[j] = &saturationv1.DBQueryPerfPoint{
				TimeBucketMs: p.TimeBucketMs, P50Ms: p.P50Ms, P95Ms: p.P95Ms, P99Ms: p.P99Ms, OpsPerSec: p.OpsPerSec,
			}
		}
		series[i] = &saturationv1.DBQueryPerfSeries{
			QueryHash: sr.QueryHash, QueryLabel: sr.QueryLabel, CollectionName: sr.CollectionName,
			CallCount: sr.CallCount, Points: pts,
		}
	}
	return &saturationv1.DBQuerySeriesResponse{
		BucketSizeSeconds: resp.BucketSizeSeconds, Series: series, Truncated: resp.Truncated,
	}
}

func toProtoDBSummary(resp dbdet.QuerySummary) *saturationv1.DBQuerySummaryResponse {
	svcs := make([]*saturationv1.DBServiceCalls, len(resp.Services))
	for i, sv := range resp.Services {
		svcs[i] = &saturationv1.DBServiceCalls{Service: sv.Service, CallCount: sv.CallCount}
	}
	return &saturationv1.DBQuerySummaryResponse{
		QueryHash: resp.QueryHash, QueryText: resp.QueryText, DbSystem: resp.DBSystem,
		CollectionName: resp.CollectionName, Operation: resp.OperationName,
		CallCount: resp.CallCount, ErrorCount: resp.ErrorCount,
		P50Ms: resp.P50Ms, P95Ms: resp.P95Ms, P99Ms: resp.P99Ms,
		AvgMs: resp.AvgMs, TotalTimeMs: resp.TotalTimeMs, AvgRows: resp.AvgRows, Services: svcs,
	}
}

func toProtoDBTimeseries(rows []dbdet.QueryTimeseriesPoint) *saturationv1.DBQueryTimeseriesResponse {
	items := make([]*saturationv1.DBQueryTimeseriesPoint, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.DBQueryTimeseriesPoint{
			TimeBucketMs: r.TimeBucketMs, CallCount: r.CallCount, ErrorCount: r.ErrorCount, AvgMs: r.AvgMs, P99Ms: r.P99Ms,
		}
	}
	return &saturationv1.DBQueryTimeseriesResponse{Items: items}
}

func toProtoDBExecutions(rows []dbdet.QueryExecution) *saturationv1.DBQueryExecutionsResponse {
	items := make([]*saturationv1.DBQueryExecution, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.DBQueryExecution{
			TimestampMs: r.TimestampMs, TraceId: r.TraceID, SpanId: r.SpanID,
			DurationMs: r.DurationMs, IsError: r.IsError, Service: r.Service, Host: r.Host, Rows: r.Rows,
		}
	}
	return &saturationv1.DBQueryExecutionsResponse{Items: items}
}

func toProtoKafkaTopology(resp kafkatopo.TopologyResponse) *saturationv1.KafkaTopologyResponse {
	producers := make([]*saturationv1.KafkaProducerNode, len(resp.Producers))
	for i, p := range resp.Producers {
		producers[i] = &saturationv1.KafkaProducerNode{
			Service: p.Service, RatePerSec: p.RatePerSec, ErrorRate: p.ErrorRate, P50Ms: p.P50Ms, P95Ms: p.P95Ms, P99Ms: p.P99Ms,
		}
	}
	topics := make([]*saturationv1.KafkaTopicNode, len(resp.Topics))
	for i, t := range resp.Topics {
		topics[i] = &saturationv1.KafkaTopicNode{
			Topic: t.Topic, RatePerSec: t.RatePerSec,
			ProducerCount: int32(t.ProducerCount), ConsumerGroupCount: int32(t.ConsumerGroupCount),
		}
	}
	consumers := make([]*saturationv1.KafkaConsumerNode, len(resp.Consumers))
	for i, c := range resp.Consumers {
		consumers[i] = &saturationv1.KafkaConsumerNode{
			Service: c.Service, Group: c.Group, RatePerSec: c.RatePerSec,
			ErrorRate: c.ErrorRate, P50Ms: c.P50Ms, P95Ms: c.P95Ms, P99Ms: c.P99Ms,
		}
	}
	edges := make([]*saturationv1.KafkaStreamEdge, len(resp.Edges))
	for i, e := range resp.Edges {
		edges[i] = &saturationv1.KafkaStreamEdge{Source: e.Source, Target: e.Target, Kind: e.Kind, RatePerSec: e.RatePerSec}
	}
	pathways := make([]*saturationv1.KafkaPathway, len(resp.Pathways))
	for i, p := range resp.Pathways {
		pathways[i] = &saturationv1.KafkaPathway{
			Producer: p.Producer, Topic: p.Topic, Group: p.Group, Consumer: p.Consumer,
			ProduceRatePerSec: p.ProduceRatePerSec, ConsumeRatePerSec: p.ConsumeRatePerSec, ErrorRate: p.ErrorRate,
		}
	}
	return &saturationv1.KafkaTopologyResponse{
		Producers: producers, Topics: topics, Consumers: consumers, Edges: edges, Pathways: pathways,
	}
}

func toProtoKafkaThroughput(rows []kafkaexp.TopicThroughputRow) *saturationv1.KafkaTopicThroughputResponse {
	items := make([]*saturationv1.KafkaTopicThroughputRow, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.KafkaTopicThroughputRow{
			Topic: r.Topic, BytesPerSec: r.BytesPerSec, BytesTotal: r.BytesTotal,
			RecordsPerSec: r.RecordsPerSec, RecordsTotal: r.RecordsTotal,
		}
	}
	return &saturationv1.KafkaTopicThroughputResponse{Items: items}
}

func toProtoKafkaGroupPartitions(rows []kafkaexp.GroupPartitionsRow) *saturationv1.KafkaGroupPartitionsResponse {
	items := make([]*saturationv1.KafkaGroupPartitionsRow, len(rows))
	for i, r := range rows {
		items[i] = &saturationv1.KafkaGroupPartitionsRow{
			ConsumerGroup: r.ConsumerGroup, AssignedPartitions: r.AssignedPartitions,
			TopicCount: r.TopicCount, Members: r.Members,
		}
	}
	return &saturationv1.KafkaGroupPartitionsResponse{Items: items}
}
