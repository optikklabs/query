package errors

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/services/errors/explorer"
	"github.com/optikklabs/query/internal/modules/services/errors/groups"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

const (
	defaultTracesLimit = 20
	maxTracesLimit     = 100
)

type Handler struct {
	svcs services
}

func newHandler(svcs services) *Handler { return &Handler{svcs: svcs} }

func (h *Handler) GetServiceErrorRate(w http.ResponseWriter, r *http.Request) {
	serviceName := r.URL.Query().Get("service")
	httputil.HandleRangeQuery(w, r, "Failed to query service error rate", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.groups.GetServiceErrorRate(ctx, tenantID, startMs, endMs, serviceName)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[groups.TimeSeriesPoint]{Items: rows}, nil
	})
}

func (h *Handler) QueryErrorGroups(w http.ResponseWriter, r *http.Request) {
	var req explorer.GroupsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.explorer.QueryErrorGroups(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error groups")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) QueryErrorFacets(w http.ResponseWriter, r *http.Request) {
	var req explorer.FacetsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.explorer.QueryErrorFacets(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error facets")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) QueryErrorOverview(w http.ResponseWriter, r *http.Request) {
	var req explorer.OverviewRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.explorer.QueryErrorOverview(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error overview")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) GetErrorGroupDetail(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group detail", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.groups.GetErrorGroupDetail(ctx, tenantID, startMs, endMs, groupID)
	})
}

func (h *Handler) GetErrorGroupTraces(w http.ResponseWriter, r *http.Request) {
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultTracesLimit, maxTracesLimit)
	if !ok {
		return
	}
	cur, err := cursor.Decode[groups.ErrorTracesCursor](r.URL.Query().Get("cursor"))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "invalid cursor")
		return
	}
	traces, err := h.svcs.groups.GetErrorGroupTraces(r.Context(), httputil.Tenant(r).TenantID, startMs, endMs, chi.URLParam(r, "groupId"), limit, cur)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error group traces")
		return
	}
	httputil.RespondOK(w, r, traces)
}

func (h *Handler) GetErrorGroupTimeseries(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group timeseries", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.groups.GetErrorGroupTimeseries(ctx, tenantID, startMs, endMs, groupID)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[groups.ErrorCountPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetErrorGroupLatestOccurrence(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group latest occurrence", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.groups.GetErrorGroupLatestOccurrence(ctx, tenantID, startMs, endMs, groupID)
	})
}

func (h *Handler) GetErrorGroupFacets(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group facets", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.groups.GetErrorGroupFacets(ctx, tenantID, startMs, endMs, groupID)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[groups.ErrorFacetGroup]{Items: rows}, nil
	})
}

func (h *Handler) GetErrorHotspot(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query error hotspot", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.groups.GetErrorHotspot(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[groups.ErrorHotspotCell]{Items: rows}, nil
	})
}
