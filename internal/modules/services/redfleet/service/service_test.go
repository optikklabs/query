package service

import (
	"testing"
	"time"

	"github.com/optikklabs/query/internal/modules/services/redfleet/filter"
	"github.com/optikklabs/query/internal/modules/services/redfleet/models"
)

func TestBuildEndpointRateSeries(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Minute)
	f := filter.Filters{StartMs: start.UnixMilli(), EndMs: start.Add(2 * time.Minute).UnixMilli()}
	rows := []models.EndpointRateRow{
		{BucketAt: start, OperationName: "smaller", RequestCount: 10, ErrorCount: 1, QS: []float64{12}},
		{BucketAt: start, OperationName: "busiest", RequestCount: 20, ErrorCount: 2, QS: []float64{25}},
	}

	got, err := buildEndpointRateSeries(rows, f, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Series) != 1 || got.Series[0].OperationName != "busiest" {
		t.Fatalf("top series = %#v, want busiest only", got.Series)
	}
	if got.Totals.RequestCount[0] != 30 {
		t.Fatalf("total request count = %d, want 30", got.Totals.RequestCount[0])
	}
	if len(got.TimestampsMs) != 2 || got.TimestampsMs[0] != start.UnixMilli() {
		t.Fatalf("timestampsMs = %v", got.TimestampsMs)
	}
	if got.Series[0].ErrorRate[1] != nil || got.Totals.ErrorRate[1] != nil {
		t.Fatal("empty buckets must preserve null rates")
	}
}

func TestBuildEndpointRateSeries_RejectsMissingQuantile(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Minute)
	f := filter.Filters{StartMs: start.UnixMilli(), EndMs: start.Add(2 * time.Minute).UnixMilli()}
	rows := []models.EndpointRateRow{
		{BucketAt: start, OperationName: "op", RequestCount: 5, ErrorCount: 0, QS: nil},
	}
	if _, err := buildEndpointRateSeries(rows, f, 1); err == nil {
		t.Fatal("expected error for missing quantile slice when requestCount > 0")
	}
}

func TestTopEndpointRowsUsesDeterministicTieBreak(t *testing.T) {
	now := time.Now()
	rows := []models.EndpointRateRow{
		{BucketAt: now, OperationName: "z", RequestCount: 1},
		{BucketAt: now, OperationName: "a", RequestCount: 1},
	}
	got := topEndpointRows(rows, 1)
	if len(got) != 1 || got[0].OperationName != "a" {
		t.Fatalf("topEndpointRows = %#v, want operation a", got)
	}
}
