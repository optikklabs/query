package database

import (
	"context"
	"net/http"
	"strings"

	"github.com/optikklabs/query/internal/modules/saturation/database/explorer"
	"github.com/optikklabs/query/internal/modules/saturation/database/latency"
	"github.com/optikklabs/query/internal/modules/saturation/database/querydetail"
	"github.com/optikklabs/query/internal/modules/saturation/database/shared"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svcs Services
}

func NewHandler(svcs Services) *Handler { return &Handler{svcs: svcs} }

func (h *Handler) GetDatastoreSystems(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query datastore systems", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Explorer.GetDatastoreSystems(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[explorer.DatastoreSystemRow]{Items: rows}, nil
	})
}

func (h *Handler) GetLatencyBySystem(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query latency by system", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Latency.GetLatencyBySystem(ctx, tenantID, startMs, endMs, shared.ParseFilters(r))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[latency.LatencyTimeSeries]{Items: rows}, nil
	})
}

func parseHash(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["queryHash"]
	if len(values) != 1 || !shared.QueryHashPattern.MatchString(strings.TrimSpace(values[0])) {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "queryHash must be provided once as 16 lowercase hexadecimal characters", nil)
		return "", false
	}
	return values[0], true
}

func (h *Handler) GetSummary(w http.ResponseWriter, r *http.Request) {
	hash, ok := parseHash(w, r)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query detail summary", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Detail.GetSummary(ctx, tenantID, startMs, endMs, hash, shared.ParseFilters(r))
	})
}

func (h *Handler) GetTimeseries(w http.ResponseWriter, r *http.Request) {
	hash, ok := parseHash(w, r)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query detail timeseries", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Detail.GetTimeseries(ctx, tenantID, startMs, endMs, hash, shared.ParseFilters(r))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[querydetail.QueryTimeseriesPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetExecutions(w http.ResponseWriter, r *http.Request) {
	hash, ok := parseHash(w, r)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, shared.DefaultExecutionsLimit, shared.MaxExecutionsLimit)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query detail executions", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.svcs.Detail.GetExecutions(ctx, tenantID, startMs, endMs, hash, shared.ParseFilters(r), limit)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[querydetail.QueryExecution]{Items: rows}, nil
	})
}

type queryPatternsRequest struct {
	StartMs  int64  `json:"startMs"`
	EndMs    int64  `json:"endMs"`
	Limit    int    `json:"limit"`
	Cursor   string `json:"cursor"`
	TenantID int64  `json:"-"`

	shared.ExplorerFilters
}

func (r *queryPatternsRequest) BindTenant(tenantID int64) error {
	r.TenantID = tenantID
	return filterutil.ValidateTimeRange(r.StartMs, r.EndMs)
}

func (h *Handler) QueryPatterns(w http.ResponseWriter, r *http.Request) {
	var req queryPatternsRequest
	if !httputil.BindFiltered(w, r, &req) {
		return
	}
	resp, err := h.svcs.Patterns.QueryPatterns(r.Context(), req.TenantID, req.StartMs, req.EndMs, req.ExplorerFilters, req.Limit, req.Cursor)
	if err != nil {
		httputil.RespondServiceError(w, r, err, "Failed to query database patterns")
		return
	}
	httputil.RespondOK(w, r, resp)
}

func rejectUnknownQueryParams(w http.ResponseWriter, r *http.Request, allowed map[string]struct{}) bool {
	for key := range r.URL.Query() {
		if _, ok := allowed[key]; !ok {
			httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "unknown query parameter: "+key, nil)
			return true
		}
	}
	return false
}

func requiredSingleParam(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	values := r.URL.Query()[key]
	if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, key+" is required exactly once", nil)
		return "", false
	}
	return values[0], true
}

func requireExplicitRangeParams(w http.ResponseWriter, r *http.Request) bool {
	_, ok := requiredSingleParam(w, r, "startMs")
	if !ok {
		return false
	}
	_, ok = requiredSingleParam(w, r, "endMs")
	return ok
}

func (h *Handler) GetQueryPerformanceCatalogue(w http.ResponseWriter, r *http.Request) {
	allowed := map[string]struct{}{"startMs": {}, "endMs": {}, "dbSystem": {}}
	if rejectUnknownQueryParams(w, r, allowed) || !requireExplicitRangeParams(w, r) {
		return
	}
	dbSystem, ok := requiredSingleParam(w, r, "dbSystem")
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query database query catalogue", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Performance.GetQueryPerformanceCatalogue(ctx, tenantID, startMs, endMs, dbSystem)
	})
}

func parseSeriesScope(w http.ResponseWriter, r *http.Request) (collection, queryHash string, limit int, ok bool) {
	collectionValues := r.URL.Query()["collection"]
	queryHashValues := r.URL.Query()["queryHash"]
	if (len(collectionValues) == 1) == (len(queryHashValues) == 1) {
		httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "exactly one of collection or queryHash is required", nil)
		return "", "", 0, false
	}
	if len(collectionValues) > 0 {
		if len(collectionValues) != 1 || strings.TrimSpace(collectionValues[0]) == "" {
			httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "collection must be a non-empty single value", nil)
			return "", "", 0, false
		}
		collection = collectionValues[0]
	}
	if len(queryHashValues) > 0 {
		if len(queryHashValues) != 1 || !shared.QueryHashPattern.MatchString(queryHashValues[0]) {
			httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "queryHash must be 16 lowercase hexadecimal characters", nil)
			return "", "", 0, false
		}
		queryHash = queryHashValues[0]
	}
	limit, ok = httputil.QueryLimit(w, r, shared.DefaultSeriesLimit, shared.MaxSeriesLimit)
	return collection, queryHash, limit, ok
}

func (h *Handler) GetQueryPerformanceSeries(w http.ResponseWriter, r *http.Request) {
	allowed := map[string]struct{}{
		"startMs": {}, "endMs": {}, "dbSystem": {},
		"collection": {}, "queryHash": {}, "limit": {},
	}
	if rejectUnknownQueryParams(w, r, allowed) || !requireExplicitRangeParams(w, r) {
		return
	}
	dbSystem, ok := requiredSingleParam(w, r, "dbSystem")
	if !ok {
		return
	}
	collection, queryHash, limit, ok := parseSeriesScope(w, r)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query database query series", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svcs.Performance.GetQueryPerformanceSeries(ctx, tenantID, startMs, endMs, dbSystem, collection, queryHash, limit)
	})
}
