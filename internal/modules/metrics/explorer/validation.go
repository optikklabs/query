package explorer

import (
	"fmt"
	"strings"

	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/metricquery"
)

func invalid(format string, args ...any) error {
	return errorcode.ValidationError{Msg: fmt.Sprintf(format, args...)}
}

const (
	maxQueriesPerRequest = 10
	maxGroupByKeys       = 3
	maxFiltersPerQuery   = 20
)

func validateQueryRequest(req QueryRequest) error {
	if err := filterutil.ValidateTimeRange(req.StartMs, req.EndMs); err != nil {
		return err
	}
	if metricquery.BucketDurationSeconds(req.StartMs, req.EndMs, req.Step) == 0 {
		return invalid("unsupported step %q", req.Step)
	}
	return nil
}

// ValidateQueries checks saved widgets with the same preparation as live queries.
func ValidateQueries(queries []MetricQuery) error {
	_, _, err := prepareQueries(0, QueryRequest{Queries: queries})
	return err
}

func validateQueryShape(queries []MetricQuery) error {
	if len(queries) == 0 {
		return invalid("at least one query is required")
	}
	if len(queries) > maxQueriesPerRequest {
		return invalid("at most %d queries are allowed", maxQueriesPerRequest)
	}

	ids := make(map[string]struct{}, len(queries))
	for i, query := range queries {
		if strings.TrimSpace(query.ID) == "" {
			return invalid("query %d: id is required", i+1)
		}
		if _, exists := ids[query.ID]; exists {
			return invalid("query %q: id must be unique", query.ID)
		}
		ids[query.ID] = struct{}{}
		if strings.TrimSpace(query.MetricName) == "" {
			return invalid("query %q: metricName is required", query.ID)
		}
		if len(query.GroupBy) > maxGroupByKeys {
			return invalid("query %q: at most %d group-by keys are allowed", query.ID, maxGroupByKeys)
		}
		if len(query.Where) > maxFiltersPerQuery {
			return invalid("query %q: at most %d filters are allowed", query.ID, maxFiltersPerQuery)
		}
	}
	return nil
}
