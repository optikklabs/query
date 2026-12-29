package infrastructure

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/infrastructure/fleet"
	"github.com/optikklabs/query/internal/modules/infrastructure/hosts"
	"github.com/optikklabs/query/internal/modules/infrastructure/nodes"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svcs services
}

func newHandler(svcs services) *Handler { return &Handler{svcs: svcs} }

func (h *Handler) GetAvgCPU(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query avg CPU", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.containers.GetAvgCPU(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetAvgMemory(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query avg memory", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.containers.GetAvgMemory(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetHosts(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query hosts", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.hosts.GetHosts(ctx, tenantID, startMs, endMs, r.URL.Query().Get("service"))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[hosts.Host]{Items: rows}, nil
	})
}

func (h *Handler) GetFleetPods(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	httputil.HandleRangeQuery(w, r, "Failed to query fleet pods", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.fleet.GetFleetPods(ctx, tenantID, startMs, endMs, host)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[fleet.FleetPod]{Items: rows}, nil
	})
}

func (h *Handler) GetInfrastructureNodes(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query node health", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.nodes.GetInfrastructureNodes(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[nodes.InfrastructureNode]{Items: rows}, nil
	})
}

func (h *Handler) GetInfrastructureNodeSummary(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query node summary", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.nodes.GetInfrastructureNodeSummary(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetInfrastructureNodeServices(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	httputil.HandleRangeQuery(w, r, "Failed to query node services", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.nodes.GetInfrastructureNodeServices(ctx, tenantID, host, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[nodes.InfrastructureNodeService]{Items: rows}, nil
	})
}

func (h *Handler) GetHostOverview(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	httputil.HandleRangeQuery(w, r, "Failed to query host overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.hostDetail.GetHostOverview(ctx, tenantID, host, startMs, endMs)
	})
}

func (h *Handler) GetHostSeries(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	h.respondSeries(w, r, "Failed to query host series", func(ctx context.Context, tenantID, startMs, endMs int64, metricID string) (any, error) {
		rows, err := h.svcs.hostDetail.GetHostSeries(ctx, tenantID, host, metricID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[seriesgroup.Point]{Items: rows}, nil
	})
}

func (h *Handler) GetPodOverview(w http.ResponseWriter, r *http.Request) {
	pod := chi.URLParam(r, "pod")
	httputil.HandleRangeQuery(w, r, "Failed to query pod overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.containers.GetPodOverview(ctx, tenantID, pod, startMs, endMs)
	})
}

func (h *Handler) GetPodSeries(w http.ResponseWriter, r *http.Request) {
	pod := chi.URLParam(r, "pod")
	h.respondSeries(w, r, "Failed to query pod series", func(ctx context.Context, tenantID, startMs, endMs int64, metricID string) (any, error) {
		rows, err := h.svcs.containers.GetPodSeries(ctx, tenantID, pod, metricID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[seriesgroup.Point]{Items: rows}, nil
	})
}

func (h *Handler) respondSeries(
	w http.ResponseWriter, r *http.Request, failMsg string,
	query func(ctx context.Context, tenantID, startMs, endMs int64, metricID string) (any, error),
) {
	tenantID := httputil.Tenant(r).TenantID
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	rows, err := query(r.Context(), tenantID, startMs, endMs, r.URL.Query().Get("metric"))
	if err != nil {
		httputil.RespondServiceError(w, r, err, failMsg)
		return
	}
	httputil.RespondOK(w, r, rows)
}
