package errors

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/services/errors/models"
	"github.com/optikklabs/query/internal/modules/services/errors/service"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type ErrorHandler struct {
	Service *service.Service
}

func (h *ErrorHandler) GetServiceErrorRate(w http.ResponseWriter, r *http.Request) {
	serviceName := r.URL.Query().Get("service")
	httputil.HandleRangeQuery(w, r, "Failed to query service error rate", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetServiceErrorRate(ctx, tenantID, startMs, endMs, serviceName)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.TimeSeriesPoint]{Items: rows}, nil
	})
}

func (h *ErrorHandler) QueryErrorGroups(w http.ResponseWriter, r *http.Request) {
	var req models.GroupsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.Service.QueryErrorGroups(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error groups")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *ErrorHandler) QueryErrorFacets(w http.ResponseWriter, r *http.Request) {
	var req models.FacetsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.Service.QueryErrorFacets(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error facets")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *ErrorHandler) QueryErrorOverview(w http.ResponseWriter, r *http.Request) {
	var req models.OverviewRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.Service.QueryErrorOverview(r.Context(), req)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error overview")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *ErrorHandler) GetErrorGroupDetail(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group detail", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetErrorGroupDetail(ctx, tenantID, startMs, endMs, groupID)
	})
}

const (
	defaultTracesLimit = 20
	maxTracesLimit     = 100
)

func (h *ErrorHandler) GetErrorGroupTraces(w http.ResponseWriter, r *http.Request) {
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, defaultTracesLimit, maxTracesLimit)
	if !ok {
		return
	}
	cur, err := cursor.Decode[models.ErrorTracesCursor](r.URL.Query().Get("cursor"))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "invalid cursor")
		return
	}

	traces, err := h.Service.GetErrorGroupTraces(r.Context(), httputil.Tenant(r).TenantID, startMs, endMs, chi.URLParam(r, "groupId"), limit, cur)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query error group traces")
		return
	}
	httputil.RespondOK(w, r, traces)
}

func (h *ErrorHandler) GetErrorGroupTimeseries(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group timeseries", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetErrorGroupTimeseries(ctx, tenantID, startMs, endMs, groupID)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.ErrorCountPoint]{Items: rows}, nil
	})
}

func (h *ErrorHandler) GetErrorGroupLatestOccurrence(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group latest occurrence", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.Service.GetErrorGroupLatestOccurrence(ctx, tenantID, startMs, endMs, groupID)
	})
}

func (h *ErrorHandler) GetErrorGroupFacets(w http.ResponseWriter, r *http.Request) {
	groupID := chi.URLParam(r, "groupId")
	httputil.HandleRangeQuery(w, r, "Failed to query error group facets", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetErrorGroupFacets(ctx, tenantID, startMs, endMs, groupID)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.ErrorFacetGroup]{Items: rows}, nil
	})
}

func (h *ErrorHandler) GetErrorHotspot(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query error hotspot", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.Service.GetErrorHotspot(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.ErrorHotspotCell]{Items: rows}, nil
	})
}
