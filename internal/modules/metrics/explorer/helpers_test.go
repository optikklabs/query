package explorer

import (
	"reflect"
	"testing"
)

func TestConvertFEQuery(t *testing.T) {
	query := MetricQuery{
		MetricName:  "http.server.duration",
		Aggregation: "p95",
		GroupBy:     []string{"service.name"},
		Where: []Filter{
			{Key: "environment", Operator: "eq", Value: FilterValues{"production"}},
			{Key: "http.method", Operator: "not_in", Value: FilterValues{"GET", "HEAD"}},
		},
	}

	f := toFilter(42, 1_000, 61_000, "1m", query)

	if f.TenantID != 42 || f.StartMs != 1_000 || f.EndMs != 61_000 || f.Step != "1m" {
		t.Fatalf("request envelope was not copied: %+v", f)
	}
	if f.MetricName != query.MetricName || f.Aggregation != "p95" {
		t.Fatalf("metric selection was not copied: %+v", f)
	}
	if !reflect.DeepEqual(f.GroupBy, query.GroupBy) {
		t.Fatalf("group by = %#v, want %#v", f.GroupBy, query.GroupBy)
	}
	if got := f.Tags[0]; got.Key != "environment" || got.Operator != "eq" || !reflect.DeepEqual(got.Values, []string{"production"}) {
		t.Fatalf("first tag = %#v", got)
	}
	if got := f.Tags[1]; got.Key != "http.method" || got.Operator != "not_in" || !reflect.DeepEqual(got.Values, []string{"GET", "HEAD"}) {
		t.Fatalf("second tag = %#v", got)
	}
}
