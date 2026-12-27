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
	"github.com/optikklabs/query/internal/modules/ingestion"
	"github.com/optikklabs/query/internal/modules/llm/overview"
	"github.com/optikklabs/query/internal/modules/llm/sessions"
	logmodels "github.com/optikklabs/query/internal/modules/logs/models"
	logrepo "github.com/optikklabs/query/internal/modules/logs/repository"
	logsvc "github.com/optikklabs/query/internal/modules/logs/service"
	metrics "github.com/optikklabs/query/internal/modules/metrics/explorer"
	em "github.com/optikklabs/query/internal/modules/services/errors/models"
	er "github.com/optikklabs/query/internal/modules/services/errors/repository"
	es "github.com/optikklabs/query/internal/modules/services/errors/service"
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
		if _, err := svc.Query(ctx, tenant, metrics.QueryRequest{StartMs: start, EndMs: end, Queries: []metrics.MetricQuery{{ID: "a", MetricName: "mixed", Aggregation: "sum"}}}); err == nil {
			t.Fatal("incompatible definitions merged")
		}
		names, err := svc.ListMetricNames(ctx, tenant, start, end, "counter")
		check(t, err)
		if len(names) != 1 {
			t.Fatal(names)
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
		issues := es.NewService(er.NewRepository(db))
		ov, err := issues.QueryErrorOverview(ctx, em.OverviewRequest{RangeRequest: r})
		check(t, err)
		if ov.Summary.TotalErrors != 10 || ov.Summary.NewIssues != 0 {
			t.Fatal(ov)
		}
		var group string
		check(t, db.QueryRow(ctx, "SELECT error_group_id FROM error_events WHERE tenant_id=? LIMIT 1", tenant).Scan(&group))
		facets, err := issues.GetErrorGroupFacets(ctx, tenant, start, end, group)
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
		svc := logsvc.NewService(logrepo.NewRepository(db))
		req := logmodels.QueryRequest{Limit: 1}
		req.StartMs = start
		req.EndMs = end
		check(t, req.BindTenant(tenant))
		facets, err := svc.Facets(ctx, req.Filters)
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
		if outOfRange, err := svc.GetByTraceID(ctx, tenant, "", start-60000, start-1, 10); err != nil || len(outOfRange) != 0 {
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
	t.Run("sessions", func(t *testing.T) {
		insert(t, `INSERT INTO spans (tenant_id,timestamp,trace_id,span_id,is_gen_ai,llm_session_id,gen_ai_operation,gen_ai_prompt,gen_ai_request_model,gen_ai_input_tokens)
 SELECT @id,toDateTime(@ts),toString(number),'s',true,'test','chat',repeat('a',5000),if(number=0,'gpt-4o','unknown'),100 FROM numbers(2)`)
		dashboard, err := overview.NewService(overview.NewRepository(db)).Overview(ctx, tenant, start, end)
		check(t, err)
		if dashboard.Current.Cost != nil || dashboard.Current.InputTokens != 200 {
			t.Fatal(dashboard.Current)
		}
		svc := sessions.NewService(sessions.NewRepository(db))
		first, err := svc.Detail(ctx, tenant, "test", start, end, 1, "")
		check(t, err)
		if !first.PageInfo.HasMore || len(first.Turns) != 1 || len(first.Turns[0].UserText) != 4096 || first.Turns[0].Cost == nil {
			t.Fatal("wrong first page")
		}
		last, err := svc.Detail(ctx, tenant, "test", start, end, 1, first.PageInfo.NextCursor)
		check(t, err)
		if last.PageInfo.HasMore || last.Turns[0].TraceID != "1" || last.Turns[0].Cost != nil {
			t.Fatal("wrong last page")
		}
		ov, err := svc.Overview(ctx, tenant, start, end)
		check(t, err)
		if ov.Sessions != 1 || ov.AvgCost != nil {
			t.Fatal(ov)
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
