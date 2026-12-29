package kafka

import (
	"context"
	"net/http"
	"strings"

	"github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	"github.com/optikklabs/query/internal/modules/saturation/kafka/topology"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	explorer *explorer.Service
	topology *topology.Service
}

func NewHandler(expSvc *explorer.Service, topoSvc *topology.Service) *Handler {
	return &Handler{explorer: expSvc, topology: topoSvc}
}

func (h *Handler) GetTopicThroughput(w http.ResponseWriter, r *http.Request) {
	topic := r.URL.Query().Get("topic")
	httputil.HandleRangeQuery(w, r, "Failed to query topic throughput", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.explorer.GetTopicThroughput(ctx, tenantID, startMs, endMs, topic)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[explorer.TopicThroughputRow]{Items: rows}, nil
	})
}

func (h *Handler) GetGroupPartitions(w http.ResponseWriter, r *http.Request) {
	group := r.URL.Query().Get("group")
	httputil.HandleRangeQuery(w, r, "Failed to query group partitions", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.explorer.GetGroupPartitions(ctx, tenantID, startMs, endMs, group)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[explorer.GroupPartitionsRow]{Items: rows}, nil
	})
}

func (h *Handler) GetClients(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to list kafka clients", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.topology.GetClients(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[string]{Items: rows}, nil
	})
}

func (h *Handler) GetTopology(w http.ResponseWriter, r *http.Request) {
	services := parseServices(r.URL.Query().Get("services"))
	httputil.HandleRangeQuery(w, r, "Failed to build kafka topology", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.topology.GetTopology(ctx, tenantID, startMs, endMs, services)
	})
}

func parseServices(raw string) []string {
	out := make([]string, 0, strings.Count(raw, ",")+1)
	for s := range strings.SplitSeq(raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
