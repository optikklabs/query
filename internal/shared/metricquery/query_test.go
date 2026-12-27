package metricquery

import (
	"strings"
	"testing"
	"time"
)

func TestCumulativeRollupSQLKeepsThreeNamedStages(t *testing.T) {
	sql := cumulativeRollupSQL(
		"optikk.metrics",
		" AND service IN @mr0",
		"toStartOfMinute(timestamp) AS bucket_at, [toString(service)] AS group_values",
		"bucket_at, service",
		true,
	)

	for _, want := range []string{
		"WITH\n\t\tper_series AS (",
		"max(value) AS cval",
		"GROUP BY fingerprint, sample_at, bucket_at, service",
		"increases AS (",
		"row_number() OVER w = 1 AS is_first",
		"PARTITION BY fingerprint",
		"ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW",
		"if(cval < lagInFrame(cval) OVER w, cval",
		"FROM increases",
		"WHERE NOT is_first",
		"sum(increase) AS val_sum",
		"GROUP BY bucket_at, group_values",
		"sample_at >= @displayStart",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("cumulative SQL missing %q:\n%s", want, sql)
		}
	}
}

func TestCumulativeRollupSQLWithoutGrouping(t *testing.T) {
	sql := cumulativeRollupSQL(
		"optikk.metrics",
		"",
		"toStartOfMinute(timestamp) AS bucket_at",
		"bucket_at",
		false,
	)
	if strings.Contains(sql, "group_values") {
		t.Fatalf("ungrouped cumulative SQL contains group_values:\n%s", sql)
	}
	if !strings.Contains(sql, "GROUP BY bucket_at") {
		t.Fatalf("ungrouped cumulative SQL does not aggregate by bucket:\n%s", sql)
	}
}

func TestRetentionAndPartialBuckets(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tc := range []struct {
		step       string
		days       int
		cumulative bool
	}{{"1m", 7, false}, {"5m", 14, false}, {"15m", 14, false}, {"1h", 30, false}, {"1d", 30, false}, {"1m", 30, true}} {
		f := Filters{StartMs: now.AddDate(0, 0, -tc.days-1).UnixMilli(), EndMs: now.UnixMilli(), Step: tc.step, Cumulative: tc.cumulative}
		if f.PrepareWindow(now) == nil {
			t.Fatalf("expired data accepted: %+v", tc)
		}
	}
	f := Filters{StartMs: now.UnixMilli() - 45000, EndMs: now.UnixMilli(), Step: "1m"}
	if err := f.PrepareWindow(now); err != nil || !f.raw || f.BucketSeconds(f.EndMs-60000) != 45 {
		t.Fatal(err, f)
	}
	f.StartMs -= 3 * 86400000
	if err := f.PrepareWindow(now); err != nil || !f.raw || f.StartMs != f.EndMs-3*86400000-45000 {
		t.Fatal(err, f)
	}
}
