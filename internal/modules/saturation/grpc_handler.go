package saturation

import (
	"context"
	"strings"

	"google.golang.org/grpc"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	saturationv1 "github.com/optikklabs/proto/gen/go/optikk/query/saturation/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/modules/saturation/database"
	dbshared "github.com/optikklabs/query/internal/modules/saturation/database/shared"
	kafkaexp "github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	kafkatopo "github.com/optikklabs/query/internal/modules/saturation/kafka/topology"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

func RegisterGRPC(srv grpc.ServiceRegistrar, dbSvcs database.Services, kafkaExp *kafkaexp.Service, kafkaTopo *kafkatopo.Service) {
	saturationv1.RegisterSaturationServiceServer(srv, &grpcHandler{
		db:        dbSvcs,
		kafkaExp:  kafkaExp,
		kafkaTopo: kafkaTopo,
	})
}

type grpcHandler struct {
	saturationv1.UnimplementedSaturationServiceServer
	db        database.Services
	kafkaExp  *kafkaexp.Service
	kafkaTopo *kafkatopo.Service
}

func validateDBHash(ctx context.Context, hash string) error {
	if !dbshared.QueryHashPattern.MatchString(strings.TrimSpace(hash)) {
		return grpcerr.InvalidArgument(ctx, "queryHash must be 16 lowercase hexadecimal characters")
	}
	return nil
}

func toDBFilters(dbSystem, collection string) dbshared.Filters {
	var f dbshared.Filters
	if dbSystem != "" {
		f.DBSystem = strings.Split(dbSystem, ",")
	}
	if collection != "" {
		f.Collection = strings.Split(collection, ",")
	}
	return f
}

func (g *grpcHandler) ListDatastoreSystems(ctx context.Context, req *commonv1.TimeRange) (*saturationv1.DatastoreSystemsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.db.Explorer.GetDatastoreSystems(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query datastore systems")
	}
	return toProtoDatastoreSystems(rows), nil
}

func (g *grpcHandler) GetDBLatencyBySystem(ctx context.Context, req *saturationv1.DBFilteredRangeRequest) (*saturationv1.DBLatencyBySystemResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.db.Latency.GetLatencyBySystem(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, toDBFilters(req.DbSystem, req.Service))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query latency by system")
	}
	return toProtoDBLatency(rows), nil
}

func (g *grpcHandler) QueryDBQueries(ctx context.Context, req *saturationv1.QueryDBQueriesRequest) (*saturationv1.QueryDBQueriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.db.Patterns.QueryPatterns(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, dbshared.ExplorerFilters{
		DBSystems: req.DbSystems, Collections: req.Collections, Services: req.Services, QueryText: req.QueryText,
		MinCallCount: req.MinCallCount, MaxCallCount: req.MaxCallCount,
		MinErrorCount: req.MinErrorCount, MaxErrorCount: req.MaxErrorCount,
		MinP50Ms: req.MinP50Ms, MaxP50Ms: req.MaxP50Ms,
		MinP95Ms: req.MinP95Ms, MaxP95Ms: req.MaxP95Ms,
		MinP99Ms: req.MinP99Ms, MaxP99Ms: req.MaxP99Ms,
	}, int(req.Limit), req.Cursor)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query database patterns")
	}
	return toProtoDBQueries(resp), nil
}

func (g *grpcHandler) GetDBQueryCatalogue(ctx context.Context, req *saturationv1.DBCatalogueRequest) (*saturationv1.DBQueryCatalogueResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	if strings.TrimSpace(req.DbSystem) == "" {
		return nil, grpcerr.InvalidArgument(ctx, "dbSystem is required")
	}
	resp, err := g.db.Performance.GetQueryPerformanceCatalogue(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.DbSystem)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query database query catalogue")
	}
	return toProtoDBCatalogue(resp), nil
}

func (g *grpcHandler) GetDBQuerySeries(ctx context.Context, req *saturationv1.DBSeriesRequest) (*saturationv1.DBQuerySeriesResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	if strings.TrimSpace(req.DbSystem) == "" {
		return nil, grpcerr.InvalidArgument(ctx, "dbSystem is required")
	}
	if (req.Collection != "") == (req.QueryHash != "") {
		return nil, grpcerr.InvalidArgument(ctx, "exactly one of collection or queryHash is required")
	}
	if req.QueryHash != "" && !dbshared.QueryHashPattern.MatchString(req.QueryHash) {
		return nil, grpcerr.InvalidArgument(ctx, "queryHash must be 16 lowercase hexadecimal characters")
	}
	limit, err := filterutil.Limit(int(req.Limit), dbshared.DefaultSeriesLimit, dbshared.MaxSeriesLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	resp, err := g.db.Performance.GetQueryPerformanceSeries(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.DbSystem, req.Collection, req.QueryHash, limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query database query series")
	}
	return toProtoDBSeries(resp), nil
}

func (g *grpcHandler) GetDBQuerySummary(ctx context.Context, req *saturationv1.DBQueryDetailRequest) (*saturationv1.DBQuerySummaryResponse, error) {
	if err := validateDBHash(ctx, req.QueryHash); err != nil {
		return nil, err
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.db.Detail.GetSummary(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.QueryHash, toDBFilters(req.DbSystem, req.Service))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query detail summary")
	}
	return toProtoDBSummary(resp), nil
}

func (g *grpcHandler) GetDBQueryTimeseries(ctx context.Context, req *saturationv1.DBQueryDetailRequest) (*saturationv1.DBQueryTimeseriesResponse, error) {
	if err := validateDBHash(ctx, req.QueryHash); err != nil {
		return nil, err
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.db.Detail.GetTimeseries(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.QueryHash, toDBFilters(req.DbSystem, req.Service))
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query detail timeseries")
	}
	return toProtoDBTimeseries(rows), nil
}

func (g *grpcHandler) GetDBQueryExecutions(ctx context.Context, req *saturationv1.DBQueryDetailRequest) (*saturationv1.DBQueryExecutionsResponse, error) {
	if err := validateDBHash(ctx, req.QueryHash); err != nil {
		return nil, err
	}
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	limit, err := filterutil.Limit(int(req.Limit), dbshared.DefaultExecutionsLimit, dbshared.MaxExecutionsLimit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid limit")
	}
	rows, err := g.db.Detail.GetExecutions(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.QueryHash, toDBFilters(req.DbSystem, req.Service), limit)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query detail executions")
	}
	return toProtoDBExecutions(rows), nil
}

func (g *grpcHandler) GetKafkaTopology(ctx context.Context, req *saturationv1.KafkaTopologyRequest) (*saturationv1.KafkaTopologyResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	resp, err := g.kafkaTopo.GetTopology(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Services)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to build kafka topology")
	}
	return toProtoKafkaTopology(resp), nil
}

func (g *grpcHandler) GetKafkaTopicThroughput(ctx context.Context, req *saturationv1.KafkaTopicRequest) (*saturationv1.KafkaTopicThroughputResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.kafkaExp.GetTopicThroughput(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Topic)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query topic throughput")
	}
	return toProtoKafkaThroughput(rows), nil
}

func (g *grpcHandler) GetKafkaGroupPartitions(ctx context.Context, req *saturationv1.KafkaGroupRequest) (*saturationv1.KafkaGroupPartitionsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.kafkaExp.GetGroupPartitions(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs, req.Group)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to query group partitions")
	}
	return toProtoKafkaGroupPartitions(rows), nil
}

func (g *grpcHandler) GetKafkaClients(ctx context.Context, req *commonv1.TimeRange) (*saturationv1.KafkaClientsResponse, error) {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return nil, grpcerr.FromService(ctx, err, "invalid range")
	}
	rows, err := g.kafkaTopo.GetClients(ctx, contracts.TenantFrom(ctx).TenantID, req.StartMs, req.EndMs)
	if err != nil {
		return nil, grpcerr.FromService(ctx, err, "Failed to list kafka clients")
	}
	return &saturationv1.KafkaClientsResponse{Items: rows}, nil
}
