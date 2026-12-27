package overview

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"

	"github.com/optikklabs/query/internal/modules/llm/shared/pricing"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
)

// Apply each predicate to the whole trace before sorting and pagination.
// Cost uses every LLM span, including calls outside a matching vendor.
func tracePredicates(filters []TracePredicate) (string, []any, error) {
	var where strings.Builder
	var args []any
	priced := false
	invalid := errorcode.ValidationError{Msg: "invalid LLM trace predicate"}
	columns := map[string]string{"service": "service", "vendor": "gen_ai_system", "model": "gen_ai_request_model", "userId": "llm_user_id", "sessionId": "llm_session_id"}
	for i, f := range filters {
		if len(f.Values) == 0 || slices.Contains(f.Values, "") {
			return "", nil, invalid
		}
		key := fmt.Sprintf("predicate%d", i)
		bind := "@" + key
		switch f.Field {
		case "cost":
			if len(f.Values) != 1 || !slices.Contains([]string{"eq", "gt", "gte", "lt", "lte"}, f.Op) {
				return "", nil, invalid
			}
			amount, err := strconv.ParseFloat(f.Values[0], 64)
			if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
				return "", nil, invalid
			}
			op := filterutil.CmpSQL(f.Op)
			if f.Op == "eq" {
				op = "="
			}
			if !priced {
				args = append(args, pricing.Args()...)
				priced = true
			}
			args = append(args, clickhouse.Named(key, amount))
			where.WriteString(" AND trace_id IN (SELECT trace_id" + llmSpansPrewhere + " GROUP BY trace_id HAVING " + pricing.SpanCostSQL + op + bind + ")")
		case "search":
			if len(f.Values) != 1 || f.Op != "contains" {
				return "", nil, invalid
			}
			args = append(args, clickhouse.Named(key, f.Values[0]))
			where.WriteString(" AND (positionCaseInsensitiveUTF8(concat(name,' ',service)," + bind + ")>0 OR trace_id IN (SELECT trace_id" + llmSpansPrewhere + " WHERE positionCaseInsensitiveUTF8(concat(service,' ',gen_ai_system,' ',gen_ai_request_model,' ',llm_user_id,' ',llm_session_id,' ',prompt_preview)," + bind + ")>0))")
		default:
			if !slices.Contains([]string{"eq", "in", "neq", "not_in"}, f.Op) {
				return "", nil, invalid
			}
			negative := f.Op == "neq" || f.Op == "not_in"
			if f.Field == "status" {
				ok, failed := false, false
				for _, v := range f.Values {
					switch strings.ToLower(v) {
					case "ok":
						ok = true
					case "error":
						failed = true
					default:
						return "", nil, invalid
					}
				}
				if ok && failed {
					if negative {
						where.WriteString(" AND 0")
					}
					continue
				}
				if failed != negative {
					where.WriteString(" AND (has_error OR trace_id IN " + llmErrorTraces + ")")
				} else {
					where.WriteString(" AND NOT has_error AND trace_id NOT IN " + llmErrorTraces)
				}
				continue
			}
			var condition string
			if f.Field == "operation" {
				condition = "name IN " + bind
			} else if col, found := columns[f.Field]; found {
				condition = "trace_id IN (SELECT trace_id" + llmSpansPrewhere + " WHERE " + col + " IN " + bind + ")"
			} else {
				return "", nil, invalid
			}
			args = append(args, clickhouse.Named(key, f.Values))
			if negative {
				condition = "NOT (" + condition + ")"
			}
			where.WriteString(" AND " + condition)
		}
	}
	return where.String(), args, nil
}
