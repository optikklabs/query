package dashboards

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/segmentio/encoding/json"

	"github.com/optikklabs/query/internal/modules/metrics/explorer"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

const maxWidgetsPerPage = 30

// Widget specs come from the metrics widget builder; these are the only
// values it produces.
var (
	panelTypes        = []string{"metrics-timeseries", "metrics-value", "metrics-toplist", "metrics-table"}
	layoutVariants    = []string{"standard-chart", "kpi", "ranking", "detail-table"}
	steps             = []string{"1m", "5m", "15m", "1h", "1d"}
	spaceAggregations = []string{"avg", "sum", "min", "max"}
	formulaToken      = regexp.MustCompile(`^(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[eE][+-]?[0-9]+)?|^[A-Za-z_][A-Za-z_0-9]*`)
)

// panelSpecProbe holds the spec fields the server checks. The spec is stored
// verbatim and returned as-is; the web reads it back with the same contract.
type panelSpecProbe struct {
	Version       *int   `json:"version,omitempty"`
	ID            string `json:"id"`
	Title         string `json:"title"`
	PanelType     string `json:"panelType"`
	LayoutVariant string `json:"layoutVariant"`
	Legend        *bool  `json:"legend"`
	Smooth        *bool  `json:"smooth"`
	Layout        *struct {
		X *float64 `json:"x"`
		Y *float64 `json:"y"`
		W *float64 `json:"w"`
		H *float64 `json:"h"`
	} `json:"layout"`
	Query *struct {
		Kind             string              `json:"kind"`
		Step             string              `json:"step"`
		SpaceAggregation string              `json:"spaceAggregation"`
		Queries          []builderQueryProbe `json:"queries"`
		Formulas         []struct {
			ID         string `json:"id"`
			Expression string `json:"expression"`
		} `json:"formulas,omitempty"`
	} `json:"query"`
}

type builderQueryProbe struct {
	explorer.MetricQuery
	SpaceAggregation string `json:"spaceAggregation"`
}

func invalid(format string, args ...any) error {
	return errorcode.ValidationError{Msg: fmt.Sprintf(format, args...)}
}

func validateWidget(spec json.RawMessage) error {
	p := panelSpecProbe{Version: new(1)}
	// The web reads the original JSON with case-sensitive field names.
	if rest, err := json.Parse(spec, &p, json.DontMatchCaseInsensitiveStructFields); err != nil || len(rest) != 0 {
		return invalid("spec must be a valid panel spec object")
	}
	switch {
	case p.Version == nil || *p.Version != 1:
		return invalid("unsupported widget version")
	case strings.TrimSpace(p.ID) == "":
		return invalid("spec.id is required")
	case strings.TrimSpace(p.Title) == "":
		return invalid("spec.title is required")
	case p.Legend == nil || p.Smooth == nil:
		return invalid("spec.legend and spec.smooth are required")
	case !slices.Contains(panelTypes, p.PanelType):
		return invalid("spec.panelType %q is not supported", p.PanelType)
	case !slices.Contains(layoutVariants, p.LayoutVariant):
		return invalid("spec.layoutVariant %q is not supported", p.LayoutVariant)
	}
	if err := validateLayout(p); err != nil {
		return err
	}
	q := p.Query
	switch {
	case q == nil:
		return invalid("spec.query is required")
	case q.Kind != "metrics":
		return invalid("spec.query.kind %q is not supported; expected \"metrics\"", q.Kind)
	case !slices.Contains(steps, q.Step):
		return invalid("spec.query.step %q is not supported", q.Step)
	case !slices.Contains(spaceAggregations, q.SpaceAggregation):
		return invalid("spec.query.spaceAggregation %q is not supported", q.SpaceAggregation)
	}
	queries := make([]explorer.MetricQuery, len(q.Queries))
	ids := make(map[string]bool, len(queries))
	for idx, item := range q.Queries {
		if item.Where == nil || item.GroupBy == nil {
			return invalid("each query requires where and groupBy")
		}
		if !slices.Contains(spaceAggregations, item.SpaceAggregation) {
			return invalid("invalid space aggregation")
		}
		ids[item.ID] = true
		queries[idx] = item.MetricQuery
	}
	if err := explorer.ValidateQueries(queries); err != nil {
		return err
	}
	for _, formula := range q.Formulas {
		if strings.TrimSpace(formula.ID) == "" || !validFormula(formula.Expression, ids) {
			return invalid("invalid formula %q", formula.ID)
		}
	}
	return nil
}

// Match the builder grammar without evaluating the expression.
func validFormula(expression string, ids map[string]bool) bool {
	depth, operand := 0, true
	for s := strings.TrimSpace(expression); s != ""; s = strings.TrimSpace(s) {
		switch {
		case operand && s[0] == '(':
			depth++
		case !operand && s[0] == ')' && depth > 0:
			depth--
		case !operand && strings.ContainsRune("+-*/", rune(s[0])):
			operand = true
		case operand:
			token := formulaToken.FindString(s)
			if token == "" {
				return false
			}
			if token[0] == '.' || (token[0] >= '0' && token[0] <= '9') {
				if _, err := strconv.ParseFloat(token, 64); err != nil {
					return false
				}
			} else if !ids[token] {
				return false
			}
			operand = false
			s = s[len(token):]
			continue
		default:
			return false
		}
		s = s[1:]
	}
	return depth == 0 && !operand
}

func validateLayout(p panelSpecProbe) error {
	l := p.Layout
	switch {
	case l == nil || l.X == nil || l.Y == nil || l.W == nil || l.H == nil:
		return invalid("spec.layout requires x, y, w and h")
	case *l.W <= 0 || *l.H <= 0:
		return invalid("spec.layout w and h must be positive")
	case *l.X < 0 || *l.Y < 0:
		return invalid("spec.layout x and y must not be negative")
	}
	return nil
}
