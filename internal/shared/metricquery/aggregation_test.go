package metricquery

import "testing"

func TestResolveMetricKind(t *testing.T) {
	tests := []struct {
		name       string
		kind       Kind
		cumulative bool
		histogram  bool
		wantErr    bool
	}{
		{name: "cumulative counter", kind: Kind{MetricType: "Sum", Temporality: "Cumulative", IsMonotonic: true, Variants: 1}, cumulative: true},
		{name: "delta counter", kind: Kind{MetricType: "Sum", Temporality: "Delta", IsMonotonic: true, Variants: 1}},
		{name: "non-monotonic sum", kind: Kind{MetricType: "Sum", Temporality: "Cumulative", Variants: 1}},
		{name: "gauge", kind: Kind{MetricType: "Gauge", Variants: 1}},
		{name: "histogram", kind: Kind{MetricType: "Histogram", Temporality: "Delta", Variants: 1}, histogram: true},
		{name: "exponential histogram", kind: Kind{MetricType: "ExponentialHistogram", Temporality: "Delta", Variants: 1}, histogram: true},
		{name: "summary", kind: Kind{MetricType: "Summary", Variants: 1}, wantErr: true},
		{name: "unknown", kind: Kind{MetricType: "Unknown", Variants: 1}, wantErr: true},
		{name: "cumulative histogram", kind: Kind{MetricType: "Histogram", Temporality: "Cumulative", Variants: 1}, cumulative: true, histogram: true},
		{name: "mixed variants", kind: Kind{MetricType: "Sum", Variants: 2}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cumulative, histogram, err := ResolveKind(tc.kind)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ResolveKind() error = %v, wantErr %v", err, tc.wantErr)
			}
			if cumulative != tc.cumulative || histogram != tc.histogram {
				t.Fatalf("ResolveKind() = (%v, %v), want (%v, %v)", cumulative, histogram, tc.cumulative, tc.histogram)
			}
		})
	}
}

func TestValidateAggregationForMode(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		aggregation           string
		cumulative, histogram bool
		wantErr               bool
	}{
		{name: "cumulative rate", aggregation: "rate", cumulative: true},
		{name: "cumulative sum", aggregation: "sum", cumulative: true},
		{name: "cumulative average", aggregation: "avg", cumulative: true, wantErr: true},
		{name: "histogram p95", aggregation: "p95", histogram: true},
		{name: "histogram minimum", aggregation: "min", histogram: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateAggregation(tc.aggregation, tc.cumulative, tc.histogram)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateAggregation() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestCumulativeValueSupportsSumAndRate(t *testing.T) {
	row := Row{Sum: 120}
	got, err := cumulativeValue(row, "sum", 60)
	if err != nil || got != 120 {
		t.Fatalf("cumulative sum = (%v, %v), want (120, nil)", got, err)
	}
	got, err = cumulativeValue(row, "rate", 60)
	if err != nil || got != 2 {
		t.Fatalf("cumulative rate = (%v, %v), want (2, nil)", got, err)
	}
	if _, err := cumulativeValue(row, "avg", 60); err == nil {
		t.Fatal("expected error for unsupported cumulative aggregation")
	}
}

func TestQuantileForRejectsMissing(t *testing.T) {
	if _, err := quantileFor(nil, "p95"); err == nil {
		t.Fatal("expected error for empty quantiles")
	}
	if _, err := quantileFor([]float64{1, 2}, "p99"); err == nil {
		t.Fatal("expected error for out-of-range quantile")
	}
}
