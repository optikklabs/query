package pricing

import "github.com/ClickHouse/clickhouse-go/v2"

type modelPrice struct {
	In  float64
	Out float64
}

var table = map[string]modelPrice{
	"gpt-4o":                   {In: 2.50, Out: 10.00},
	"gpt-4o-mini":              {In: 0.15, Out: 0.60},
	"gpt-4.1":                  {In: 2.00, Out: 8.00},
	"gpt-4.1-mini":             {In: 0.40, Out: 1.60},
	"gpt-4.1-nano":             {In: 0.10, Out: 0.40},
	"gpt-5":                    {In: 1.25, Out: 10.00},
	"gpt-5-mini":               {In: 0.25, Out: 2.00},
	"gpt-5-nano":               {In: 0.05, Out: 0.40},
	"o3":                       {In: 2.00, Out: 8.00},
	"o3-mini":                  {In: 1.10, Out: 4.40},
	"o4-mini":                  {In: 1.10, Out: 4.40},
	"claude-opus-4-7":          {In: 5.00, Out: 25.00},
	"claude-opus-4-6":          {In: 5.00, Out: 25.00},
	"claude-opus-4-5":          {In: 5.00, Out: 25.00},
	"claude-sonnet-4-6":        {In: 3.00, Out: 15.00},
	"claude-sonnet-4-5":        {In: 3.00, Out: 15.00},
	"claude-opus-4-1":          {In: 15.00, Out: 75.00},
	"claude-haiku-4-5":         {In: 1.00, Out: 5.00},
	"claude-3-7-sonnet-latest": {In: 3.00, Out: 15.00},
	"claude-3-5-sonnet-latest": {In: 3.00, Out: 15.00},
	"gemini-1.5-pro":           {In: 1.25, Out: 5.00},
	"gemini-2.0-flash":         {In: 0.10, Out: 0.40},
	"gemini-2.5-pro":           {In: 1.25, Out: 10.00},
	"gemini-2.5-flash":         {In: 0.30, Out: 2.50},
	"text-embedding-3-small":   {In: 0.02, Out: 0},
	"text-embedding-3-large":   {In: 0.13, Out: 0},
}

func Args() []any {
	models := make([]string, 0, len(table))
	in := make([]float64, 0, len(table))
	out := make([]float64, 0, len(table))
	for m, p := range table {
		models = append(models, m)
		in = append(in, p.In)
		out = append(out, p.Out)
	}
	return []any{
		clickhouse.Named("priceModels", models),
		clickhouse.Named("priceIn", in),
		clickhouse.Named("priceOut", out),
	}
}

// A partial price would understate usage. Return null for the entire group.
var (
	SpanCostSQL   = tokenCostSQL("gen_ai_input_tokens", "gen_ai_output_tokens")
	RollupCostSQL = tokenCostSQL("input_tokens", "output_tokens")
)

// Known cost helpers sum only priced models alongside an unpriced count so
// dashboards can display known spend without hiding unpriced traffic.
var (
	KnownSpanCostSQL     = knownTokenCostSQL("gen_ai_input_tokens", "gen_ai_output_tokens")
	KnownRollupCostSQL   = knownTokenCostSQL("input_tokens", "output_tokens")
	UnpricedSpanCountSQL = unpricedCountSQL("gen_ai_input_tokens", "gen_ai_output_tokens")
	UnpricedRollupSQL    = unpricedCountSQL("input_tokens", "output_tokens")
)

func unpricedExpr(inCol, outCol string) string {
	return "NOT has(@priceModels, gen_ai_request_model) AND (gen_ai_request_model != '' OR " + inCol + " + " + outCol + " > 0)"
}

func knownTokenCostSQL(inCol, outCol string) string {
	return "sum((" + inCol + " * transform(gen_ai_request_model, @priceModels, @priceIn, 0.) + " +
		outCol + " * transform(gen_ai_request_model, @priceModels, @priceOut, 0.)) / 1e6)"
}

func unpricedCountSQL(inCol, outCol string) string {
	return "countIf(" + unpricedExpr(inCol, outCol) + ")"
}

func tokenCostSQL(inCol, outCol string) string {
	return "if(" + unpricedCountSQL(inCol, outCol) + " > 0, NULL, " + knownTokenCostSQL(inCol, outCol) + ")"
}

func CostOf(model string, in, out uint64) *float64 {
	p, ok := table[model]
	if !ok && (model != "" || in+out > 0) {
		return nil
	}
	return new((float64(in)*p.In + float64(out)*p.Out) / 1e6)
}

// Add propagates unavailable prices through a running total.
func Add(total, cost *float64) *float64 {
	if total == nil || cost == nil {
		return nil
	}
	*total += *cost
	return total
}
