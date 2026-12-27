package httputil

import (
	"context"
	"fmt"
	"net/http"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

// RangeQuery runs one tenant-scoped query over a time window.
type RangeQuery func(ctx context.Context, tenantID, startMs, endMs int64) (any, error)

// HandleRangeQuery parses the required time range, runs query and writes
// the result, mapping service errors to their HTTP status.
func HandleRangeQuery(w http.ResponseWriter, r *http.Request, errMessage string, query RangeQuery) {
	HandleBoundedRange(w, r, filterutil.MaxTimeRangeMs, errMessage, query)
}

func HandleBoundedRange(w http.ResponseWriter, r *http.Request, maxMs int64, errMessage string, query RangeQuery) {
	startMs, endMs, ok := requireRange(w, r, maxMs)
	if !ok {
		return
	}
	runRangeQuery(w, r, startMs, endMs, errMessage, query)
}

func runRangeQuery(w http.ResponseWriter, r *http.Request, startMs, endMs int64, errMessage string, query RangeQuery) {
	resp, err := query(r.Context(), Tenant(r).TenantID, startMs, endMs)
	if err != nil {
		RespondServiceError(w, r, err, errMessage)
		return
	}
	RespondOK(w, r, resp)
}

// HandleComparableRangeQuery is HandleRangeQuery that, when the request asks
// for a comparison window, also runs query over that window in parallel.
func HandleComparableRangeQuery(w http.ResponseWriter, r *http.Request, errMessage string, query RangeQuery) {
	startMs, endMs, ok := ParseRequiredRange(w, r)
	if !ok {
		return
	}
	shift, err := comparisonShift(r.URL.Query().Get("compareTo"), endMs-startMs)
	if err != nil {
		RespondErrorWithCause(w, r, http.StatusBadRequest, errorcode.Validation, err.Error(), nil)
		return
	}
	if shift == 0 {
		runRangeQuery(w, r, startMs, endMs, errMessage, query)
		return
	}
	cmpStart, cmpEnd := startMs-shift, endMs-shift

	tenantID := Tenant(r).TenantID
	var primary, comparison any
	group, groupCtx := errgroup.WithContext(r.Context())
	group.Go(func() error {
		var err error
		primary, err = query(groupCtx, tenantID, startMs, endMs)
		return err
	})
	group.Go(func() error {
		var err error
		if comparison, err = query(groupCtx, tenantID, cmpStart, cmpEnd); err != nil {
			return fmt.Errorf("comparison query: %w", err)
		}
		return nil
	})
	if err := group.Wait(); err != nil {
		RespondServiceError(w, r, err, errMessage)
		return
	}
	RespondOKWithComparison(w, r, primary, comparison)
}
