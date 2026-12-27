package dashboards

import (
	"database/sql"
	"errors"
	"os"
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
