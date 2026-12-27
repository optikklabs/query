package infrastructure

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/modules/infrastructure/models"
	"github.com/optikklabs/query/internal/modules/infrastructure/service"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	Service *service.Service
}

func (h *Handler) GetAvgCPU(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query avg CPU", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetAvgCPU(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetAvgMemory(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query avg memory", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetAvgMemory(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetHosts(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query hosts", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetHosts(ctx, tenantID, startMs, endMs, r.URL.Query().Get("service"))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.Host]{Items: rows}, nil
	})
}

func (h *Handler) GetFleetPods(w http.ResponseWriter, r *http.Request) {
	host := r.URL.Query().Get("host")
	httputil.HandleRangeQuery(w, r, "Failed to query fleet pods", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetFleetPods(ctx, tenantID, startMs, endMs, host)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.FleetPod]{Items: rows}, nil
	})
}

func (h *Handler) GetInfrastructureNodes(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query node health", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetInfrastructureNodes(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.InfrastructureNode]{Items: rows}, nil
	})
}

func (h *Handler) GetInfrastructureNodeSummary(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query node summary", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetInfrastructureNodeSummary(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) GetInfrastructureNodeServices(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	httputil.HandleRangeQuery(w, r, "Failed to query node services", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetInfrastructureNodeServices(ctx, tenantID, host, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.InfrastructureNodeService]{Items: rows}, nil
	})
}

func (h *Handler) GetHostOverview(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	httputil.HandleRangeQuery(w, r, "Failed to query host overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetHostOverview(ctx, tenantID, host, startMs, endMs)
	})
}

func (h *Handler) GetHostSeries(w http.ResponseWriter, r *http.Request) {
	host := chi.URLParam(r, "host")
	h.respondSeries(w, r, "Failed to query host series", func(ctx context.Context, tenantID, startMs, endMs int64, metricID string) (any, error) {
		rows, err := h.Service.GetHostSeries(ctx, tenantID, host, metricID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.SeriesPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetPodOverview(w http.ResponseWriter, r *http.Request) {
	pod := chi.URLParam(r, "pod")
	httputil.HandleRangeQuery(w, r, "Failed to query pod overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetPodOverview(ctx, tenantID, pod, startMs, endMs)
	})
}

func (h *Handler) GetPodSeries(w http.ResponseWriter, r *http.Request) {
	pod := chi.URLParam(r, "pod")
	h.respondSeries(w, r, "Failed to query pod series", func(ctx context.Context, tenantID, startMs, endMs int64, metricID string) (any, error) {
		rows, err := h.Service.GetPodSeries(ctx, tenantID, pod, metricID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.SeriesPoint]{Items: rows}, nil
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
