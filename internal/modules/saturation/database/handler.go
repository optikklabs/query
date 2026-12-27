package database

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/optikklabs/query/internal/modules/saturation/database/filter"
	"github.com/optikklabs/query/internal/modules/saturation/database/models"
	"github.com/optikklabs/query/internal/modules/saturation/database/repository"
	"github.com/optikklabs/query/internal/modules/saturation/database/service"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/httputil"
)

var queryHashPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

type Handler struct {
	service *service.Service
}

func NewHandler(databaseService *service.Service) *Handler {
	return &Handler{service: databaseService}
}

func (h *Handler) GetDatastoreSystems(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query datastore systems", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.service.GetDatastoreSystems(ctx, tenantID, startMs, endMs)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.DatastoreSystemRow]{Items: rows}, nil
	})
}

func (h *Handler) GetLatencyBySystem(w http.ResponseWriter, r *http.Request) {
	httputil.HandleRangeQuery(w, r, "Failed to query latency by system", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.service.GetLatencyBySystem(ctx, tenantID, startMs, endMs, filter.ParseFilters(r))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.LatencyTimeSeries]{Items: rows}, nil
	})
}

func parseHash(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["queryHash"]
	if len(values) != 1 || !queryHashPattern.MatchString(strings.TrimSpace(values[0])) {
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
		return h.service.GetSummary(ctx, tenantID, startMs, endMs, hash, filter.ParseFilters(r))
	})
}

func (h *Handler) GetTimeseries(w http.ResponseWriter, r *http.Request) {
	hash, ok := parseHash(w, r)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query detail timeseries", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.service.GetTimeseries(ctx, tenantID, startMs, endMs, hash, filter.ParseFilters(r))
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.QueryTimeseriesPoint]{Items: rows}, nil
	})
}

func (h *Handler) GetExecutions(w http.ResponseWriter, r *http.Request) {
	hash, ok := parseHash(w, r)
	if !ok {
		return
	}
	limit, ok := httputil.QueryLimit(w, r, repository.DefaultExecutionsLimit, repository.MaxExecutionsLimit)
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query detail executions", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		rows, err := h.service.GetExecutions(ctx, tenantID, startMs, endMs, hash, filter.ParseFilters(r), limit)
		if err != nil {
			return nil, err
		}
		return contracts.ItemsResponse[models.QueryExecution]{Items: rows}, nil
	})
}

type queryPatternsRequest struct {
	StartMs  int64  `json:"startMs"`
	EndMs    int64  `json:"endMs"`
	Limit    int    `json:"limit"`
	Cursor   string `json:"cursor"`
	TenantID int64  `json:"-"`

	filter.ExplorerFilters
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
	resp, err := h.service.QueryPatterns(r.Context(), req.TenantID, req.StartMs, req.EndMs, req.ExplorerFilters, req.Limit, req.Cursor)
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
	if _, ok := requiredSingleParam(w, r, "startMs"); !ok {
		return false
	}
	if _, ok := requiredSingleParam(w, r, "endMs"); !ok {
		return false
	}
	return true
}

func (h *Handler) GetQueryPerformanceCatalogue(w http.ResponseWriter, r *http.Request) {
	allowed := map[string]struct{}{"startMs": {}, "endMs": {}, "dbSystem": {}}
	if rejectUnknownQueryParams(w, r, allowed) {
		return
	}
	if !requireExplicitRangeParams(w, r) {
		return
	}
	dbSystem, ok := requiredSingleParam(w, r, "dbSystem")
	if !ok {
		return
	}
	httputil.HandleRangeQuery(w, r, "Failed to query database query catalogue", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.service.GetQueryPerformanceCatalogue(ctx, tenantID, startMs, endMs, dbSystem)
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
		if len(queryHashValues) != 1 || !queryHashPattern.MatchString(queryHashValues[0]) {
			httputil.RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, "queryHash must be 16 lowercase hexadecimal characters", nil)
			return "", "", 0, false
		}
		queryHash = queryHashValues[0]
	}
	limit, ok = httputil.QueryLimit(w, r, repository.DefaultSeriesLimit, repository.MaxSeriesLimit)
	return collection, queryHash, limit, ok
}

func (h *Handler) GetQueryPerformanceSeries(w http.ResponseWriter, r *http.Request) {
	allowed := map[string]struct{}{
		"startMs": {}, "endMs": {}, "dbSystem": {},
		"collection": {}, "queryHash": {}, "limit": {},
	}
	if rejectUnknownQueryParams(w, r, allowed) {
		return
	}
	if !requireExplicitRangeParams(w, r) {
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
		return h.service.GetQueryPerformanceSeries(ctx, tenantID, startMs, endMs, dbSystem, collection, queryHash, limit)
	})
}
