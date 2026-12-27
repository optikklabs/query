package scores

import (
	"math"
	"testing"
)

func TestValidateScore(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		value *float64
		label string
		valid bool
	}{
		{"numeric", nil, "", false}, {"numeric", new(math.Inf(1)), "", false}, {"boolean", new(2.0), "", false},
		{"categorical", nil, "", false}, {"categorical", new(0.0), "ok", false},
		{"categorical", nil, "ok", true}, {"numeric", new(0.0), "", true}, {"boolean", new(0.0), "", true},
	} {
		if (validateScore(tc.kind, tc.value, tc.label) == "") != tc.valid {
			t.Fatal(tc)
		}
	}
}

func TestSummarySeparatesTypes(t *testing.T) {
	got := summarize([]summaryRow{
		{Name: "quality", DataType: "numeric", Count: 2, Mean: 3},
		{Name: "quality", DataType: "boolean", Count: 2, Mean: 0.5},
		{Name: "quality", DataType: "categorical", Count: 1, Category: "a"},
		{Name: "quality", DataType: "categorical", Count: 2, Category: "b"},
	})
	if len(got) != 3 || *got[0].Mean != 3 || *got[1].TrueRate != 0.5 || got[1].Mean != nil || got[2].Mean != nil || got[2].Count != 3 || got[2].Categories["b"] != 2 {
		t.Fatal(got)
	}
}
