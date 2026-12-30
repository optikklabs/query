package groups

import (
	"testing"
	"time"
)

func TestBuildServiceErrorRatePoints(t *testing.T) {
	start := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	raw := []RawServiceRateRow{
		{Service: "frontend", BucketAt: start.Add(5 * time.Minute), RequestCount: 10, ErrorCount: 2, DurationMsSum: 100},
		{Service: "", BucketAt: start.Add(5 * time.Minute), RequestCount: 3, ErrorCount: 0, DurationMsSum: 30},
	}

	sparse := buildServiceErrorRatePoints(start.UnixMilli(), end.UnixMilli(), "", raw)
	if len(sparse) != 1 || sparse[0].ServiceName != "frontend" || sparse[0].ErrorCount != 2 {
		t.Fatalf("multi-service points = %+v, want 1 sparse frontend row", sparse)
	}

	dense := buildServiceErrorRatePoints(start.UnixMilli(), end.UnixMilli(), "frontend", raw[:1])
	if len(dense) != 288 {
		t.Fatalf("single-service points = %d, want 288 dense 5m buckets", len(dense))
	}
}
