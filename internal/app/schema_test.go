package app

import (
	"database/sql"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	_ "github.com/go-sql-driver/mysql"

	"github.com/optikklabs/query/internal/modules/alerting/evaluator"
	"github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"
	ingestion "github.com/optikklabs/query/internal/modules/ingestion/core"
	"github.com/optikklabs/query/internal/modules/llm/overview"
	"github.com/optikklabs/query/internal/modules/llm/scores"
	llmtraces "github.com/optikklabs/query/internal/modules/llm/traces"
	logsexp "github.com/optikklabs/query/internal/modules/logs/explorer"
	logsfacets "github.com/optikklabs/query/internal/modules/logs/facets"
	logstrace "github.com/optikklabs/query/internal/modules/logs/tracelogs"
	metrics "github.com/optikklabs/query/internal/modules/metrics/core"
	kafka "github.com/optikklabs/query/internal/modules/saturation/kafka/explorer"
	issuesexp "github.com/optikklabs/query/internal/modules/services/errors/explorer"
	issuesgrp "github.com/optikklabs/query/internal/modules/services/errors/groups"
	traces "github.com/optikklabs/query/internal/modules/traces/explorer"
	"github.com/optikklabs/query/internal/shared/spanfilter"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSchemaClickHouse(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_CLICKHOUSE")
	if addr == "" {
		t.Skip("requires disposable ingest schema")
	}
	db, err := clickhouse.Open(&clickhouse.Options{Addr: []string{addr}, Auth: clickhouse.Auth{Database: "optikk", Username: "default", Password: "localdev"}})
	check(t, err)
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	tenant := int64(rand.Uint32())
	now := time.Now().UTC().Truncate(time.Minute)
	start, end := now.Add(-time.Minute).UnixMilli(), now.UnixMilli()
	insert := func(t *testing.T, s string) {
		t.Helper()
		check(t, db.Exec(ctx, s, clickhouse.Named("id", tenant), clickhouse.Named("ts", start/1000)))
	}
	t.Run("rates and latest values", func(t *testing.T) {
		insert(t, `INSERT INTO metrics (tenant_id,timestamp,metric_name,temporality,fingerprint,value,host) VALUES
 (@id,toDateTime(@ts),'io','Cumulative',55,100,'host'),
 (@id,toDateTime(@ts)+2,'io','Cumulative',55,110,'host'),
 (@id,toDateTime(@ts)+4,'io','Cumulative',55,3,'host'),
 (@id,toDateTime(@ts)+11,'io','Cumulative',55,1000,'host')`)
		points, err := seriesgroup.NewRepository(db).QuerySeries(ctx, tenant, "host", "host", start+1000, start+11000, seriesgroup.Def{ID: "io", MetricNames: []string{"io"}, LabelSQL: "'disk'", Agg: seriesgroup.Rate})
		check(t, err)
		if len(points) != 1 || points[0].Value != 1.3 {
			t.Fatal(points)
		}
		insert(t, `INSERT INTO metrics (tenant_id,timestamp,metric_name,value,attributes) VALUES
 (@id,toDateTime(@ts)+3,'kafka.consumer_group.members',3,map('messaging.consumer.group.name','g')),
 (@id,toDateTime(@ts)+2,'kafka.consumer_group.members',9,map('messaging.consumer.group.name','g'))`)
		groups, err := kafka.NewRepository(db).QueryGroupPartitions(ctx, tenant, start, end, "g")
		check(t, err)
		if len(groups) != 1 || groups[0].Members != 3 {
			t.Fatal(groups)
		}
	})
	t.Run("usage retries and active series", func(t *testing.T) {
		for _, id := range []string{"one", "two", "one"} {
			insert(t, `INSERT INTO ingestion_stats (tenant_id,bucket_hour,signal,service,environment,increment_id,record_count) VALUES (@id,toStartOfHour(toDateTime(@ts)),'logs','svc','`+id+`','`+id+`',2)`)
		}
		repo := ingestion.NewRepository(db)
		rows, err := repo.ServiceUsage(ctx, tenant, start-3600000, start, end)
		check(t, err)
		if len(rows) != 1 || rows[0].Count != 4 || rows[0].Env != "All environments" {
			t.Fatal(rows)
		}
		counts, err := repo.MetricCardinality(ctx, tenant, start+1000, start+2500)
		check(t, err)
		if len(counts) != 3 || counts[0].Count != 2 {
			t.Fatal(counts)
		}
	})
	t.Run("subsecond rollups", func(t *testing.T) {
		for _, sample := range []string{
			"(@id,toDateTime64(@ts,9)+INTERVAL 900 MILLISECOND,'reverse',3),(@id,toDateTime64(@ts,9)+INTERVAL 100 MILLISECOND,'forward',9)",
			"(@id,toDateTime64(@ts,9)+INTERVAL 100 MILLISECOND,'reverse',9),(@id,toDateTime64(@ts,9)+INTERVAL 900 MILLISECOND,'forward',3)",
		} {
			insert(t, "INSERT INTO metrics (tenant_id,timestamp,metric_name,value) VALUES "+sample)
		}
		for _, table := range []string{"metrics_1m_v2", "metrics_5m_v2", "metrics_1h_v2"} {
			var matched uint64
			check(t, db.QueryRow(ctx, "SELECT count() FROM (SELECT metric_name FROM "+table+" WHERE tenant_id=@id AND metric_name IN ('forward','reverse') GROUP BY metric_name HAVING argMaxMerge(val_last)=3 AND sum(val_count)=2 AND sum(val_sum)=12)", clickhouse.Named("id", tenant)).Scan(&matched))
			if matched != 2 {
				t.Fatalf("%s: %d correct series, want 2", table, matched)
			}
		}
	})
	t.Run("metrics", func(t *testing.T) {
		insert(t, `INSERT INTO metrics_series (tenant_id,timestamp,metric_name,metric_type,temporality,fingerprint,is_monotonic) VALUES
 (@id,@ts-3600,'counter','Sum','Cumulative',1,true),(@id,@ts,'single','Sum','Cumulative',2,true),
 (@id,@ts,'dist','Histogram','Delta',3,false),(@id,@ts,'g','Gauge','Unspecified',4,false),(@id,@ts,'cum','Histogram','Cumulative',5,false),
 (@id,@ts,'flat','Sum','Cumulative',6,true),(@id,@ts,'mixed','Sum','Delta',7,false),(@id,@ts,'mixed','Gauge','Delta',7,false)`)
		insert(t, `INSERT INTO metrics (tenant_id,timestamp,metric_name,fingerprint,value,hist_sum,hist_count,hist_buckets,hist_counts) VALUES
 (@id,toDateTime64(@ts,9),'counter',1,2,0,0,[],[]),
 (@id,toDateTime64(@ts,9)+INTERVAL 100 MILLISECOND,'counter',1,6,0,0,[],[]),
 (@id,toDateTime64(@ts,9)+INTERVAL 200 MILLISECOND,'counter',1,1,0,0,[],[]),
 (@id,toDateTime64(@ts,9),'single',2,42,0,0,[],[]),
 (@id,toDateTime64(@ts-10,9),'cum',5,0,10,2,[10],[2,0]),
 (@id,toDateTime64(@ts,9),'cum',5,0,25,5,[10],[5,0]),
 (@id,toDateTime64(@ts-1,9),'flat',6,9,0,0,[],[]),(@id,toDateTime64(@ts,9),'flat',6,9,0,0,[],[]),
 (@id,toDateTime64(@ts+1,9),'dist',3,0,0,1,[0],[1,0]),
 (@id,toDateTime64(@ts,9),'dist',3,0,nan,4,[0],[4,0]),
 (@id,toDateTime64(@ts+1,9),'g',4,3,0,0,[],[]),(@id,toDateTime64(@ts+45,9),'g',4,9,0,0,[],[])`)
		backend := query.NewMetricBackend(db)
		for _, tc := range []struct {
			name, agg string
			value     float64
			valid     bool
		}{{"counter", "sum", 5, true}, {"single", "sum", 0, false}, {"flat", "sum", 0, true}, {"dist", "count", 5, true}, {"dist", "p95", 0, true}, {"dist", "avg", 0, false}, {"g", "avg", 6, true}, {"cum", "avg", 5, true}, {"cum", "p95", 9.5, true}} {
			t.Run(tc.name+tc.agg, func(t *testing.T) {
				mon := models.MonitorRow{TenantID: tenant, Query: models.MonitorQuery{Metric: &models.MetricQuery{Metric: tc.name, Aggregation: tc.agg, WindowSec: 60}}}
				got, err := backend.Scalar(ctx, mon, now)
				check(t, err)
				if got.HasData != tc.valid || math.IsNaN(got.Value) || math.Abs(got.Value-tc.value) > 1e-10 {
					t.Errorf("scalar %+v, want %+v", got, tc)
				}
			})
		}
		svc := metrics.NewService(metrics.NewRepository(db))
		names, err := svc.ListMetricNames(ctx, tenant, start, end, "mixed", 0)
		check(t, err)
		if len(names) == 0 || !names[0].Incompatible {
			t.Fatal(names)
		}
		if _, err := svc.Query(ctx, tenant, metrics.QueryRequest{StartMs: start, EndMs: end, Queries: []metrics.MetricQuery{{ID: "a", MetricName: "mixed", Aggregation: "sum"}}}); err == nil {
			t.Fatal("incompatible definitions merged")
		}
		names, err = svc.ListMetricNames(ctx, tenant, start, end, "counter", 0)
		check(t, err)
		if len(names) != 1 {
			t.Fatal(names)
		}
		names, err = svc.ListMetricNames(ctx, tenant, start, end, "", 1)
		check(t, err)
		if len(names) != 1 {
			t.Fatalf("limit=1 returned %d names", len(names))
		}
		if _, err := svc.ListMetricNames(ctx, tenant, start, end, "", metrics.MaxMetricNamesLimit+1); err == nil {
			t.Fatal("expected error for limit > max")
		}
		for _, tc := range []struct {
			name, agg string
			start     int64
			want      float64
		}{{"counter", "sum", end - 7200000, 5}, {"g", "avg", start + 30000, 9}, {"g", "rate", start + 30000, 0.3}, {"cum", "avg", start, 5}} {
			resp, err := svc.Query(ctx, tenant, metrics.QueryRequest{StartMs: tc.start, EndMs: end, Queries: []metrics.MetricQuery{{ID: "a", MetricName: tc.name, Aggregation: tc.agg}}})
			check(t, err)
			r := resp.Results["a"]
			if len(r.Series) != 1 || len(r.TimestampsMs) != int((end-tc.start+59999)/60000) {
				t.Fatalf("%s: %+v", tc.name, r)
			}
			if tc.name == "counter" && r.Series[0].Values[0] != nil {
				t.Fatal("missing sample filled with zero")
			}
			if v := r.Series[0].Values[len(r.TimestampsMs)-1]; v == nil || *v != tc.want {
				t.Errorf("%s last = %v", tc.name, v)
			}
		}
	})
	t.Run("spans", func(t *testing.T) {
		insert(t, `INSERT INTO spans (tenant_id,timestamp,trace_id,span_id,parent_span_id,service,service_version,has_error,db_system,pod)
 SELECT @id,toDateTime(@ts),toString(number),'root','','api','v1',false,'','' FROM numbers(10)`)
		insert(t, `INSERT INTO spans (tenant_id,timestamp,trace_id,span_id,parent_span_id,service,service_version,has_error,db_system,pod)
 SELECT @id,toDateTime(@ts)-if(number=10,90000,0),toString(number),'child','root','db','v2',true,'mysql',toString(number) FROM numbers(11)`)
		r := spanfilter.RangeRequest{Filters: spanfilter.Filters{StartMs: start, EndMs: end}}
		check(t, r.BindTenant(tenant))
		r.ServiceVersions = []string{"v2"}
		r.HasError = new(true)
		svc := traces.NewService(traces.NewRepository(db))
		rows, err := svc.Query(ctx, traces.QueryRequest{RangeRequest: r, Limit: 20})
		check(t, err)
		if len(rows.Results) != 10 || !rows.Results[0].HasError {
			t.Fatal(rows)
		}
		trend, err := svc.QueryTrend(ctx, traces.TrendRequest{RangeRequest: r})
		check(t, err)
		var count uint64
		for _, bucket := range trend {
			count += bucket.Errors
		}
		if count != 10 {
			t.Fatal(trend)
		}
		r.ExcludeServices = []string{"db"}
		rows, err = svc.Query(ctx, traces.QueryRequest{RangeRequest: r, Limit: 20})
		check(t, err)
		if len(rows.Results) != 0 {
			t.Fatal(rows)
		}
		r.ExcludeServices = nil
		r.Attributes = []spanfilter.AttrFilter{{Key: "db.system", Op: "eq", Value: "mysql"}}
		issues := issuesexp.NewService(issuesexp.NewRepository(db))
		ov, err := issues.QueryErrorOverview(ctx, issuesexp.OverviewRequest{RangeRequest: r})
		check(t, err)
		if ov.Summary.TotalErrors != 10 || ov.Summary.NewIssues != 0 {
			t.Fatal(ov)
		}
		var group string
		check(t, db.QueryRow(ctx, "SELECT error_group_id FROM error_events WHERE tenant_id=? LIMIT 1", tenant).Scan(&group))
		facets, err := issuesgrp.NewService(issuesgrp.NewRepository(db)).GetErrorGroupFacets(ctx, tenant, start, end, group)
		check(t, err)
		for _, g := range facets {
			if g.Key == "pod" && len(g.Facets) == 9 && g.Facets[8].Count == 2 && *g.Facets[0].Pct == 10 {
				return
			}
		}
		t.Fatal(facets)
	})
	t.Run("logs", func(t *testing.T) {
		insert(t, `INSERT INTO logs (tenant_id,timestamp,ts_bucket,log_id,severity_text,body) SELECT @id,toDateTime(@ts),intDiv(@ts,300)*300,toString(number),'ERROR','same' FROM numbers(2)`)
		svc := logsexp.NewService(logsexp.NewRepository(db))
		req := logsexp.QueryRequest{Limit: 1}
		req.StartMs = start
		req.EndMs = end
		check(t, req.BindTenant(tenant))
		facets, err := logsfacets.NewService(logsfacets.NewRepository(db)).Facets(ctx, req.Filters)
		check(t, err)
		if len(facets.Severity) != 1 || facets.Severity[0] != "ERROR" {
			t.Fatal(facets)
		}
		page, err := svc.Query(ctx, req)
		check(t, err)
		if !page.PageInfo.HasMore || page.Results[0].SeverityBucket != 4 {
			t.Fatal(page)
		}
		req.Cursor = page.PageInfo.NextCursor
		last, err := svc.Query(ctx, req)
		check(t, err)
		if last.PageInfo.HasMore || len(last.Results) != 1 || last.Results[0].ID == page.Results[0].ID {
			t.Fatal(last)
		}
		if outOfRange, err := logstrace.NewService(logstrace.NewRepository(db)).GetByTraceID(ctx, tenant, "", start-60000, start-1, 10); err != nil || len(outOfRange) != 0 {
			t.Fatal(outOfRange, err)
		}
		repo := ingestion.NewRepository(db)
		for _, tc := range []struct {
			from int64
			want uint64
		}{{start, 2}, {start + 1, 0}} {
			got, err := repo.Verify(ctx, tenant, tc.from, end)
			check(t, err)
			if got.Logs != tc.want {
				t.Fatal(got)
			}
		}
	})
	t.Run("typed scores", func(t *testing.T) {
		insert(t, `INSERT INTO llm_scores(tenant_id,timestamp,name,data_type,value,string_value) VALUES
 (@id,toDateTime(@ts),'same','numeric',2,''),(@id,toDateTime(@ts),'same','numeric',4,''),
 (@id,toDateTime(@ts),'same','boolean',1,''),(@id,toDateTime(@ts),'same','boolean',0,''),
 (@id,toDateTime(@ts),'same','categorical',0,'good'),(@id,toDateTime(@ts),'same','categorical',0,'bad')`)
		result, err := scores.NewService(scores.NewRepository(db), nil).Summary(ctx, tenant, start, end)
		check(t, err)
		items := result.Items
		if len(items) != 3 || items[0].TrueRate == nil || *items[0].TrueRate != 0.5 || items[1].Mean != nil || items[1].Categories["good"] != 1 || items[1].Count != 2 || items[2].Mean == nil || *items[2].Mean != 3 {
			t.Fatal(items)
		}
	})
	t.Run("llm overview and traces", func(t *testing.T) {
		insert(t, `INSERT INTO spans (tenant_id,timestamp,trace_id,span_id,is_gen_ai,llm_session_id,gen_ai_operation,gen_ai_prompt,gen_ai_request_model,gen_ai_input_tokens,duration_nano)
 SELECT @id,toDateTime(@ts),toString(number),'s',true,'test','chat',repeat('a',5000),if(number=0,'gpt-4o','unknown'),100,1001000 FROM numbers(2)`)
		dashboard, err := overview.NewService(overview.NewRepository(db)).Overview(ctx, tenant, start, end)
		check(t, err)
		if dashboard.Current.Cost != nil || dashboard.Current.InputTokens != 200 {
			t.Fatal(dashboard.Current)
		}
		llm := llmtraces.NewService(llmtraces.NewRepository(db))
		req := llmtraces.TracesQueryRequest{StartMs: start, EndMs: end, Limit: 1, MinDurationMs: new(1.001), MaxDurationMs: new(1.001)}
		page, err := llm.QueryTraces(ctx, tenant, req)
		check(t, err)
		if !page.PageInfo.HasMore || len(page.Results) != 1 || page.Results[0].TraceID != "1" {
			t.Fatal(page)
		}
		req.Cursor = page.PageInfo.NextCursor
		page, err = llm.QueryTraces(ctx, tenant, req)
		check(t, err)
		if page.PageInfo.HasMore || len(page.Results) != 1 || page.Results[0].TraceID != "0" {
			t.Fatal(page)
		}
		req.Cursor = ""
		req.Predicates = []llmtraces.TracePredicate{{Field: "cost", Op: "gte", Values: []string{"0"}}, {Field: "sessionId", Op: "eq", Values: []string{"test"}}}
		filtered, err := llm.QueryTraces(ctx, tenant, req)
		check(t, err)
		if len(filtered.Results) != 1 || filtered.Results[0].TraceID != "0" || filtered.PageInfo.HasMore {
			t.Fatal(filtered)
		}
	})
}

func TestSchemaClaim(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_MYSQL")
	if addr == "" {
		t.Skip("requires disposable query schema")
	}
	db, err := sql.Open("mysql", "root:localdev@tcp("+addr+")/optikk?parseTime=true")
	check(t, err)
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	id := time.Now().UnixNano()
	_, err = db.ExecContext(ctx, "INSERT INTO monitor_state(monitor_id,next_evaluation_at,claimed_by,claimed_until) VALUES (?,UTC_TIMESTAMP(),'current',UTC_TIMESTAMP()+INTERVAL 5 MINUTE)", id)
	check(t, err)
	repo := evaluator.NewRepository(db)
	args := evaluator.UpdateStateArgs{MonitorID: id, ClaimID: "stale", PrevStatus: "no_data", NewStatus: "ok", LastEvaluatedAt: time.Now(), NextEvaluationAt: time.Now()}
	if err := repo.UpdateState(ctx, args); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	args.ClaimID = "current"
	check(t, repo.UpdateState(ctx, args))
}
