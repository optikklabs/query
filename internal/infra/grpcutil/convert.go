package grpcutil

import (
	"context"
	"encoding/json"

	"google.golang.org/protobuf/types/known/structpb"

	commonv1 "github.com/optikklabs/proto/gen/go/optikk/query/common/v1"
	tracesv1 "github.com/optikklabs/proto/gen/go/optikk/query/traces/v1"
	"github.com/optikklabs/query/internal/infra/grpcerr"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/spanfilter"
	"github.com/optikklabs/query/internal/shared/topology"
)

func NullableDoubles(vals []*float64) []*commonv1.NullableDouble {
	out := make([]*commonv1.NullableDouble, len(vals))
	for i, v := range vals {
		out[i] = &commonv1.NullableDouble{Value: v}
	}
	return out
}

func FilterOpToString(op commonv1.FilterOp) string {
	switch op {
	case commonv1.FilterOp_FILTER_OP_EQ:
		return "eq"
	case commonv1.FilterOp_FILTER_OP_NEQ:
		return "neq"
	case commonv1.FilterOp_FILTER_OP_CONTAINS:
		return "contains"
	case commonv1.FilterOp_FILTER_OP_REGEX:
		return "regex"
	case commonv1.FilterOp_FILTER_OP_GT:
		return "gt"
	case commonv1.FilterOp_FILTER_OP_GTE:
		return "gte"
	case commonv1.FilterOp_FILTER_OP_LT:
		return "lt"
	case commonv1.FilterOp_FILTER_OP_LTE:
		return "lte"
	case commonv1.FilterOp_FILTER_OP_EXISTS:
		return "exists"
	case commonv1.FilterOp_FILTER_OP_NOT_EXISTS:
		return "not_exists"
	default:
		return ""
	}
}

func AttrFiltersFromProto(items []*commonv1.AttributeFilter) []filterutil.AttrFilter {
	if len(items) == 0 {
		return nil
	}
	out := make([]filterutil.AttrFilter, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, filterutil.AttrFilter{
			Key:   item.Key,
			Op:    FilterOpToString(item.Op),
			Value: item.Value,
		})
	}
	return out
}

func SuggestRequestFromProto(req *commonv1.SuggestRequest) filterutil.SuggestRequest {
	return filterutil.SuggestRequest{
		StartMs: req.StartMs,
		EndMs:   req.EndMs,
		Field:   req.Field,
		Prefix:  req.Prefix,
		Limit:   int(req.Limit),
	}
}

func SuggestionsToProto(items []filterutil.Suggestion) *commonv1.SuggestionsResponse {
	out := make([]*commonv1.Suggestion, len(items))
	for i, item := range items {
		out[i] = &commonv1.Suggestion{Value: item.Value, Count: item.Count}
	}
	return &commonv1.SuggestionsResponse{Items: out}
}

func PageInfoToProto(p contracts.PageInfo) *commonv1.PageInfo {
	return &commonv1.PageInfo{
		HasMore:    p.HasMore,
		NextCursor: p.NextCursor,
		Limit:      int32(p.Limit),
	}
}

func JSONToStruct(raw json.RawMessage) (*structpb.Struct, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil //nolint:nilnil // empty or null JSON maps to an unset proto message
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return structpb.NewStruct(m)
}

func StructToJSON(s *structpb.Struct) (json.RawMessage, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s.AsMap())
}

func JSONToList(raw json.RawMessage) (*structpb.ListValue, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil //nolint:nilnil // empty or null JSON maps to an unset proto list
	}
	var items []any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	return structpb.NewList(items)
}

func ListToJSON(lv *structpb.ListValue) (json.RawMessage, error) {
	if lv == nil {
		return nil, nil
	}
	return json.Marshal(lv.AsSlice())
}

func Uint16PtrToUint32(p *uint16) *uint32 {
	if p == nil {
		return nil
	}
	v := uint32(*p)
	return &v
}

func IntPtrToInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func Int32PtrToInt(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func TopologyToProto(t topology.TopologyResponse) *commonv1.TopologyResponse {
	nodes := make([]*commonv1.ServiceNode, len(t.Nodes))
	for i, n := range t.Nodes {
		nodes[i] = &commonv1.ServiceNode{
			Name:         n.Name,
			RequestCount: n.RequestCount,
			ErrorCount:   n.ErrorCount,
			ErrorRate:    n.ErrorRate,
			P50Ms:        n.P50Ms,
			P95Ms:        n.P95Ms,
			P99Ms:        n.P99Ms,
			Health:       n.Health,
		}
	}
	edges := make([]*commonv1.ServiceEdge, len(t.Edges))
	for i, e := range t.Edges {
		edges[i] = &commonv1.ServiceEdge{
			Source:     e.Source,
			Target:     e.Target,
			CallCount:  e.CallCount,
			ErrorCount: e.ErrorCount,
			ErrorRate:  e.ErrorRate,
			P50Ms:      e.P50Ms,
			P95Ms:      e.P95Ms,
		}
	}
	return &commonv1.TopologyResponse{Nodes: nodes, Edges: edges}
}

func TraceFiltersFromProto(pf *tracesv1.TraceFilters) spanfilter.Filters {
	if pf == nil {
		return spanfilter.Filters{}
	}
	return spanfilter.Filters{
		StartMs:         pf.StartMs,
		EndMs:           pf.EndMs,
		Services:        pf.Services,
		ServiceVersions: pf.ServiceVersions,
		Operations:      pf.Operations,
		SpanKinds:       pf.SpanKinds,
		HTTPMethods:     pf.HttpMethods,
		HTTPStatuses:    pf.HttpStatuses,
		Statuses:        pf.Statuses,
		Environments:    pf.Environments,
		PeerServices:    pf.PeerServices,
		ExceptionTypes:  pf.ExceptionTypes,
		TraceID:         pf.TraceId,
		MinDurationMs:   pf.MinDurationMs,
		MaxDurationMs:   pf.MaxDurationMs,
		HasError:        pf.HasError,
		ExcludeServices: pf.ExcludeServices,
		ExcludeStatuses: pf.ExcludeStatuses,
		Search:          pf.Search,
		Message:         pf.Message,
		Attributes:      AttrFiltersFromProto(pf.Attributes),
	}
}

func BindSpanRange(ctx context.Context, pf *tracesv1.TraceFilters) (spanfilter.RangeRequest, error) {
	if pf == nil {
		return spanfilter.RangeRequest{}, grpcerr.InvalidArgument(ctx, "filters are required")
	}
	r := spanfilter.RangeRequest{Filters: TraceFiltersFromProto(pf)}
	if err := r.BindTenant(contracts.TenantFrom(ctx).TenantID); err != nil {
		return spanfilter.RangeRequest{}, grpcerr.FromService(ctx, err, "invalid filters")
	}
	return r, nil
}
