package dashboards

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"github.com/optikklabs/query/internal/shared/errorcode"
)

func TestSchemaWidgetLimit(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_MYSQL")
	if addr == "" {
		t.Skip("requires disposable query schema")
	}
	db, err := sql.Open("mysql", "root:localdev@tcp("+addr+")/optikk?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	res, err := db.ExecContext(ctx, "INSERT INTO dashboard_pages (tenant_id,name) VALUES (1,'test')")
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(db)
	results := make(chan error, maxWidgetsPerPage+2)
	for range cap(results) {
		go func() {
			_, err := repo.CreateWidget(ctx, widgetInsertArgs{PageID: id, TenantID: 1, SpecJSON: []byte("{}")})
			results <- err
		}()
	}
	var created int
	for range cap(results) {
		err := <-results
		if err == nil {
			created++
		} else if !errors.As(err, new(errorcode.ValidationError)) {
			t.Error(err)
		}
	}
	if created != maxWidgetsPerPage {
		t.Fatal(created)
	}
}

func TestSchemaPartialUpdate(t *testing.T) {
	addr := os.Getenv("OPTIKK_TEST_MYSQL")
	if addr == "" {
		t.Skip("run with the disposable database harness")
	}
	db, err := sql.Open("mysql", "root:localdev@tcp("+addr+")/optikk?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	s := NewService(NewRepository(db))
	if _, err := s.CreatePage(t.Context(), 91, 5, CreatePageRequest{}); err == nil {
		t.Fatal("empty name accepted")
	}
	page, err := s.CreatePage(t.Context(), 91, 5, CreatePageRequest{Name: "First", Description: "keep", Tags: []string{"prod"}, IsFavorite: true, Icon: "chart", IconColor: "red"})
	if err != nil {
		t.Fatal(err)
	}
	var req UpdatePageRequest
	raw := []byte(`{"name":"Renamed","description":null}`)
	if err = json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	p, err := s.UpdatePage(t.Context(), 91, 5, page.ID, req)
	if err != nil {
		t.Fatal(err)
	}

	if p.Description != page.Description || p.IsFavorite != page.IsFavorite || p.Icon != page.Icon || p.IconColor != page.IconColor || len(p.Tags) != 1 || p.Tags[0] != "prod" {
		t.Error("rename changed unrelated fields")
	}

	p, err = s.UpdatePage(t.Context(), 91, 5, page.ID, UpdatePageRequest{Tags: &[]string{}, IsFavorite: new(false), Description: new("")})
	if err != nil || p.Name != "Renamed" || p.IsFavorite || len(p.Tags) != 0 || p.Description != "" {
		t.Fatal(p, err)
	}
	updates := make(chan error, 2)
	for _, req := range []UpdatePageRequest{{Icon: new("bell")}, {Description: new("updated"), Tags: &[]string{"Test"}}} {
		go func() { _, err := s.UpdatePage(t.Context(), 91, 5, page.ID, req); updates <- err }()
	}
	for range 2 {
		if err := <-updates; err != nil {
			t.Fatal(err)
		}
	}
	current, err := s.GetPage(t.Context(), 91, page.ID)
	if err != nil || current.Icon != "bell" || current.Description != "updated" {
		t.Fatal(current, err)
	}
	q := ListPagesQuery{ByName: true, Limit: 100, OwnerID: new(int64(5)), IncludeTags: true}
	for j := range 101 {
		_, err = db.ExecContext(t.Context(), `INSERT INTO dashboard_pages(tenant_id,name,tags_json,created_by_user_id) VALUES(91,'same','["test"]',?)`, 5+j/100)
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.ListPages(t.Context(), 91, q)
	if err != nil || first.Total != 101 || first.TagCounts["test"] != 101 || first.TagCounts["Test"] != 1 || !first.PageInfo.HasMore {
		t.Fatal(first.Total, first.TagCounts, err)
	}
	q.Cursor = first.PageInfo.NextCursor
	last, err := s.ListPages(t.Context(), 91, q)
	if err != nil || len(last.Results) != 1 || last.Results[0].ID <= first.Results[99].ID || last.PageInfo.NextCursor != "" {
		t.Fatal(last, err)
	}
	spec, err := os.ReadFile("testdata/widget.json")
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreatePage(t.Context(), 91, 5, CreatePageRequest{Name: "import", Widgets: []CreateWidgetRequest{{Spec: spec}}})
	if err != nil || created.WidgetCount != 1 {
		t.Fatal(created, err)
	}
	_, err = s.CreatePage(t.Context(), 91, 5, CreatePageRequest{Name: "invalid", Widgets: []CreateWidgetRequest{{Spec: spec}, {Spec: json.RawMessage("{}")}}})
	if err == nil {
		t.Fatal("accepted incomplete import")
	}
}

func TestWidgetContract(t *testing.T) {
	for _, name := range []string{"widget", "invalid-widget"} {
		spec, err := os.ReadFile("testdata/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := validateWidget(spec); (err == nil) != (name == "widget") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestWidgetFieldCase(t *testing.T) {
	spec, err := os.ReadFile("testdata/widget.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"panelType", "x", "queries", "metricName", "groupBy"} {
		bad := strings.Replace(string(spec), `"`+key+`"`, `"`+strings.ToUpper(key)+`"`, 1)
		if validateWidget([]byte(bad)) == nil {
			t.Errorf("accepted miscapitalized %s", key)
		}
	}
}

func TestFormulaReferences(t *testing.T) {
	for expression, ok := range map[string]bool{"(a+b)*1e-3": true, "a/unknown": false, "a+": false, "a(b)": false, "a**b": false, "1e999": false, "a+NaN": false, "Inf": false, "Infinity": false} {
		if validFormula(expression, map[string]bool{"a": true, "b": true}) != ok {
			t.Error(expression)
		}
	}
}
