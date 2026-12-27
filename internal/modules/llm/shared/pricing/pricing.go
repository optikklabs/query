package pricing

import "github.com/ClickHouse/clickhouse-go/v2"

type modelPrice struct {
	In  float64
	Out float64
}

var table = map[string]modelPrice{
	"gpt-4o":                 {In: 2.50, Out: 10.00},
	"gpt-4o-mini":            {In: 0.15, Out: 0.60},
	"gpt-4.1":                {In: 2.00, Out: 8.00},
	"gpt-4.1-mini":           {In: 0.40, Out: 1.60},
	"o3":                     {In: 2.00, Out: 8.00},
	"claude-sonnet-4-5":      {In: 3.00, Out: 15.00},
	"claude-opus-4-1":        {In: 15.00, Out: 75.00},
	"claude-haiku-4-5":       {In: 1.00, Out: 5.00},
	"gemini-1.5-pro":         {In: 1.25, Out: 5.00},
	"gemini-2.0-flash":       {In: 0.10, Out: 0.40},
	"text-embedding-3-small": {In: 0.02, Out: 0},
	"text-embedding-3-large": {In: 0.13, Out: 0},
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

func tokenCostSQL(inCol, outCol string) string {
	return "if(countIf(NOT has(@priceModels, gen_ai_request_model) AND (gen_ai_request_model != '' OR " + inCol + " + " + outCol + " > 0)) > 0, NULL, sum((" + inCol + " * transform(gen_ai_request_model, @priceModels, @priceIn, 0.) + " +
		outCol + " * transform(gen_ai_request_model, @priceModels, @priceOut, 0.)) / 1e6))"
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
