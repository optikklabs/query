package monitors

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/optikklabs/query/internal/modules/alerting/shared/models"
)

func TestMonitorWindows(t *testing.T) {
	for _, agg := range []string{"rate", "count", "p95"} {
		for _, sec := range []int{30, 60, 90, 300} {
			err := validateMetricQuery(&models.MetricQuery{Metric: "m", Aggregation: agg, WindowSec: sec})
			if (err == nil) != (sec%60 == 0) {
				t.Fatal(agg, sec, err)
			}
		}
	}
	if validateAPMQuery(&models.APMQuery{Service: "api", Track: "hits", WindowSec: 30}) == nil {
		t.Fatal("partial APM minute accepted")
	}
}

func TestEventStatus(t *testing.T) {
	for kind, want := range map[string]string{"": "unevaluated", "triggered": "alert", "recovered": "ok", "warning": "warn", "no_data": "no_data"} {
		if got := eventStatus(kind); got != want {
			t.Fatalf("%s maps to %s", kind, got)
		}
	}
}

func TestTriggeredFilter(t *testing.T) {
	q, ok := parseListQuery(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/monitors?status=alert&status=warn", http.NoBody))
	if !ok || !slices.Equal(q.Statuses, []string{"alert", "warn"}) {
		t.Fatal(q)
	}
}
