package filterutil

import "testing"

func TestWholeNanosecondDuration(t *testing.T) {
	for _, ms := range []float64{0, 0.000001, 1.001, float64(1<<52-1) / 1e6} {
		if err := validateDurationMs("minDurationMs", &ms); err != nil {
			t.Fatal(ms, err)
		}
	}
	for _, ms := range []float64{0.0000005, float64(1<<52) / 1e6} {
		if err := validateDurationMs("minDurationMs", &ms); err == nil {
			t.Fatal(ms)
		}
	}
}
