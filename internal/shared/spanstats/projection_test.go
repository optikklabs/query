package spanstats

import (
	"math"
	"testing"
)

func TestFiniteQuantile(t *testing.T) {
	v, err := FiniteQuantile(nil, 0, false, "test")
	if err != nil || v != nil {
		t.Fatalf("hasData=false: got (%v, %v), want (nil, nil)", v, err)
	}

	v, err = FiniteQuantile([]float64{1.5, 4.2}, 1, true, "test")
	if err != nil || v == nil || *v != 4.2 {
		t.Fatalf("valid: got (%v, %v), want (4.2, nil)", v, err)
	}

	for _, tc := range []struct {
		name string
		qs   []float64
		idx  int
	}{
		{"empty slice", nil, 0},
		{"short slice", []float64{1}, 1},
		{"negative index", []float64{1}, -1},
		{"NaN", []float64{math.NaN()}, 0},
		{"+Inf", []float64{math.Inf(1)}, 0},
		{"-Inf", []float64{math.Inf(-1)}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := FiniteQuantile(tc.qs, tc.idx, true, "test"); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
