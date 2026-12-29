package redfleet

import (
	"context"
	"net/http"

	"github.com/optikklabs/query/internal/infra/cursor"
	"github.com/optikklabs/query/internal/modules/services/redfleet/endpoints"
	"github.com/optikklabs/query/internal/modules/services/redfleet/fleet"
	"github.com/optikklabs/query/internal/modules/services/redfleet/shared"
	"github.com/optikklabs/query/internal/modules/services/redfleet/summary"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

const (
	defaultEndpointLimit = 20
	defaultTopLimit      = 50
	maxLimit             = 200
)

type Handler struct {
	svcs Services
}

func NewHandler(svcs Services) *Handler { return &Handler{svcs: svcs} }

func parseFilters(r *http.Request, tenantID, startMs, endMs int64) shared.Filters {
	return shared.Filters{TenantID: tenantID, StartMs: startMs, EndMs: endMs, Services: r.URL.Query()["services"]}
}

func (h *Handler) GetFleetOverview(w http.ResponseWriter, r *http.Request) {
	httputil.HandleComparableRangeQuery(w, r, "Failed to query fleet overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Fleet.GetFleetOverview(ctx, parseFilters(r, tenantID, startMs, endMs))
	})
}

func (h *Handler) GetRequestAndErrorRateTimeSeries(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query request and error rate time series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Fleet.GetRequestAndErrorRateTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[fleet.ServicePerformancePoint]{Items: rows}, nil
	})
}

func (h *Handler) GetStatusTimeSeries(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query status time series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Fleet.GetStatusTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[fleet.StatusTimeSeriesPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetLatencyPercentilesTimeSeries(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query latency percentiles", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Fleet.GetLatencyPercentilesTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[fleet.LatencyPercentilesPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetREDByEndpointTimeSeries(w http.ResponseWriter, r *http.Request) {
	limit, ok := httputil.QueryLimit(w, r, defaultEndpointLimit, maxLimit)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query per-endpoint time series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Fleet.GetREDByEndpointTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs), limit)
	})
}

func parseTopPage(w http.ResponseWriter, r *http.Request) (int, *endpoints.TopEndpointsCursor, bool) {
	limit, ok := httputil.QueryLimit(w, r, defaultTopLimit, maxLimit)
	if !ok {
		return 0, nil, false
	}
	cur, err := cursor.Decode[endpoints.TopEndpointsCursor](r.URL.Query().Get("cursor"))
	if err != nil {
		httputil.RespondServiceError(w, r, err, "invalid cursor")
		return 0, nil, false
	}
	return limit, cur, true
}

func (h *Handler) GetTopEndpointsCombined(w http.ResponseWriter, r *http.Request) {
	limit, cur, ok := parseTopPage(w, r)
	if !ok {
		return
	}
	httputil.HandleComparableRangeQuery(w, r, "Failed to query top endpoints", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Endpoints.GetTopEndpointsCombined(ctx, parseFilters(r, tenantID, startMs, endMs), limit, cur)
	})
}

func (h *Handler) GetTopDBQueriesCombined(w http.ResponseWriter, r *http.Request) {
	limit, cur, ok := parseTopPage(w, r)
	if !ok {
		return
	}
	httputil.HandleComparableRangeQuery(w, r, "Failed to query top db queries", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Endpoints.GetTopDBQueries(ctx, parseFilters(r, tenantID, startMs, endMs), limit, cur)
	})
}

func (h *Handler) GetRequestRateTimeSeries(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query service request rate time series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Fleet.GetRequestRateTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs))
	})
}

func (h *Handler) GetServiceSummary(w http.ResponseWriter, r *http.Request) {
	httputil.HandleComparableRangeQuery(w, r, "Failed to query service summary", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Summary.GetServiceSummary(ctx, parseFilters(r, tenantID, startMs, endMs))
	})
}

func (h *Handler) GetOperationBaseline(w http.ResponseWriter, r *http.Request) {
	tenantID := httputil.Tenant(r).TenantID
	startMs, endMs, ok := httputil.ParseRequiredRange(w, r)
	if !ok {
		return
	}
	serviceName := r.URL.Query().Get("service")
	operationName := r.URL.Query().Get("operation")
	if serviceName == "" || operationName == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "service and operation are required", nil)
		return
	}
	resp, err := h.svcs.Endpoints.GetOperationBaseline(r.Context(), tenantID, startMs, endMs, serviceName, operationName)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query operation baseline")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func (h *Handler) GetServiceSaturationTimeSeries(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query service saturation time series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Summary.GetServiceSaturationTimeSeries(ctx, parseFilters(r, tenantID, startMs, endMs))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[summary.SaturationTimeSeriesPoint]{Items: rows}, nil
	})
}
