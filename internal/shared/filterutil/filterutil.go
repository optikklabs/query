package filterutil

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/optikklabs/query/internal/shared/errorcode"
)

const MaxTimeRangeMs int64 = 30 * 24 * 60 * 60 * 1000

type AttrFilter struct {
	Key   string `json:"key"`
	Op    string `json:"op,omitempty"`
	Value string `json:"value"`
}

var ValidAttrOps = map[string]struct{}{
	"eq": {}, "neq": {}, "contains": {}, "regex": {},
	"gt": {}, "gte": {}, "lt": {}, "lte": {}, "exists": {}, "not_exists": {},
}

// ValidateTimeRange checks a request window of Unix milliseconds against the default 30-day cap.
func ValidateTimeRange(startMs, endMs int64) error {
	return ValidateBoundedTimeRange(startMs, endMs, MaxTimeRangeMs)
}

// ValidateBoundedTimeRange checks a request window of Unix milliseconds; maxMs of 0 leaves its length unbounded.
func ValidateBoundedTimeRange(startMs, endMs, maxMs int64) error {
	switch {
	case startMs <= 0 || endMs <= 0:
		return errorcode.ValidationError{Msg: "startMs and endMs must be positive Unix milliseconds"}
	case startMs >= endMs:
		return errorcode.ValidationError{Msg: "startMs must be before endMs"}
	case maxMs == MaxTimeRangeMs && endMs-startMs > maxMs:
		return errorcode.ValidationError{Msg: "time range must not exceed 30 days"}
	case maxMs > 0 && endMs-startMs > maxMs:
		return errorcode.ValidationError{Msg: fmt.Sprintf("time range must not exceed %s", time.Duration(maxMs)*time.Millisecond)}
	}
	return nil
}

func validateDurationMs(name string, v *float64) error {
	if v == nil {
		return nil
	}
	ns := math.Round(*v * 1e6)
	if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || ns >= 1<<52 || ns/1e6 != *v {
		return errorcode.ValidationError{Msg: name + " must resolve to whole nanoseconds in [0, 2^52)"}
	}
	return nil
}

func ValidateDurationBounds(minMs, maxMs *float64) error {
	if err := validateDurationMs("minDurationMs", minMs); err != nil {
		return err
	}
	if err := validateDurationMs("maxDurationMs", maxMs); err != nil {
		return err
	}
	if minMs != nil && maxMs != nil && *minMs > *maxMs {
		return errorcode.ValidationError{Msg: "minDurationMs must not exceed maxDurationMs"}
	}
	return nil
}

var decimalNumber = regexp.MustCompile(`^[+-]?(\d+([.]\d*)?|[.]\d+)([eE][+-]?\d+)?$`)

func ValidateAttrs(attrs []AttrFilter) error {
	for _, af := range attrs {
		if strings.TrimSpace(af.Key) == "" {
			return errorcode.ValidationError{Msg: "attribute key is required"}
		}
		if _, ok := ValidAttrOps[af.Op]; !ok {
			return errorcode.ValidationError{Msg: fmt.Sprintf("unsupported attribute op %q", af.Op)}
		}
		switch af.Op {
		case "gt", "gte", "lt", "lte":
			if v, err := strconv.ParseFloat(af.Value, 64); !decimalNumber.MatchString(af.Value) || err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return errorcode.ValidationError{Msg: fmt.Sprintf("attribute %q: op %q requires a numeric value", af.Key, af.Op)}
			}
		case "regex":
			if _, err := regexp.Compile(af.Value); err != nil {
				return errorcode.ValidationError{Msg: fmt.Sprintf("attribute %q: invalid regex: %v", af.Key, err)}
			}
		}
	}
	return nil
}

func CmpSQL(op string) string {
	switch op {
	case "gt":
		return ">"
	case "gte":
		return ">="
	case "lt":
		return "<"
	default:
		return "<="
	}
}

// Limit resolves a requested page size: 0 (unset) means def, and anything
// outside [1, maxLimit] is a validation error.
func Limit(v, def, maxLimit int) (int, error) {
	switch {
	case v == 0:
		return def, nil
	case v < 0 || v > maxLimit:
		return 0, errorcode.ValidationError{Msg: fmt.Sprintf("limit must be between 1 and %d", maxLimit)}
	default:
		return v, nil
	}
}

type SuggestRequest struct {
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Field   string `json:"field"`
	Prefix  string `json:"prefix"`
	Limit   int    `json:"limit"`
}

type Suggestion struct {
	Value string `json:"value"`
	Count uint64 `json:"count"`
}

type SuggestionRow struct {
	Value string `ch:"value"`
	Count uint64 `ch:"count"`
}

func MapSuggestionRows(rows []SuggestionRow) []Suggestion {
	out := make([]Suggestion, len(rows))
	for i, row := range rows {
		out[i] = Suggestion(row)
	}
	return out
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// LikeSubstringPattern is a LIKE pattern matching term anywhere in a
// lower-cased value.
func LikeSubstringPattern(term string) string {
	return "%" + likeEscaper.Replace(strings.ToLower(term)) + "%"
}

// WildcardPattern turns a glob where * matches any run of characters into
// a LIKE pattern; every other character matches literally.
func WildcardPattern(glob string) string {
	return strings.ReplaceAll(likeEscaper.Replace(glob), "*", "%")
}
