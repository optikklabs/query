package dashboards

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/sqljson"
)

type Repository struct {
	db *sqlx.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: sqlx.NewDb(db, "mysql")}
}

type pageInsertArgs struct {
	TenantID        int64
	Name            string
	Description     sql.NullString
	Icon            string
	IconColor       string
	Tags            sqljson.StringList
	IsFavorite      bool
	CreatedByUserID sql.NullInt64
}

const insertPage = `
INSERT INTO optikk.dashboard_pages
  (tenant_id, name, description, icon, icon_color, tags_json, is_favorite,
   created_by_user_id, created_at)
VALUES
  (?, ?, ?, ?, ?, ?, ?, ?, ?)
`

func (r *Repository) CreatePage(ctx context.Context, row pageInsertArgs, widgets []CreateWidgetRequest) (int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := dbutil.ExecSQL(ctx, tx, "dashboards.CreatePage", insertPage,
		row.TenantID, row.Name, row.Description, row.Icon, row.IconColor,
		row.Tags, row.IsFavorite, row.CreatedByUserID, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, widget := range widgets {
		if _, err = tx.ExecContext(ctx, insertWidget, id, row.TenantID, []byte(widget.Spec), widget.Position, time.Now().UTC()); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

const updatePage = `
UPDATE optikk.dashboard_pages
   SET name = COALESCE(TRIM(?), name),
       description = IF(?, NULLIF(TRIM(?), ''), description),
       icon = IF(?, COALESCE(NULLIF(TRIM(?), ''), 'layout-grid'), icon),
       icon_color = IF(?, COALESCE(NULLIF(TRIM(?), ''), 'primary'), icon_color),
       tags_json = COALESCE(?, tags_json), is_favorite = COALESCE(?, is_favorite), updated_at = ?
 WHERE id = ? AND tenant_id = ?
`

func (r *Repository) UpdatePage(ctx context.Context, id, tenantID int64, p UpdatePageRequest) error {
	return dbutil.ExecMatched(ctx, r.db, "dashboards.UpdatePage", updatePage,
		p.Name, p.Description != nil, p.Description, p.Icon != nil, p.Icon, p.IconColor != nil, p.IconColor,
		(*sqljson.StringList)(p.Tags), p.IsFavorite, time.Now().UTC(), id, tenantID)
}

// DeletePage removes the page; its widgets go with it (ON DELETE CASCADE).
func (r *Repository) DeletePage(ctx context.Context, id, tenantID int64) error {
	return dbutil.ExecMatched(ctx, r.db, "dashboards.DeletePage",
		`DELETE FROM optikk.dashboard_pages WHERE id = ? AND tenant_id = ?`, id, tenantID)
}

const selectPageCols = `
  p.id, p.tenant_id, p.name, p.description, p.icon, p.icon_color,
  p.tags_json, p.is_favorite, p.created_by_user_id, p.created_at, p.updated_at,
  (SELECT COUNT(*) FROM optikk.dashboards d WHERE d.page_id = p.id) AS widget_count,
  u.name AS owner_name
  FROM optikk.dashboard_pages p
  LEFT JOIN optikk.users u ON u.id = p.created_by_user_id
`

func (r *Repository) GetPageByID(ctx context.Context, id, tenantID int64) (DashboardPageRow, error) {
	var row DashboardPageRow
	err := dbutil.GetSQL(ctx, r.db, "dashboards.GetPageByID", &row,
		`SELECT `+selectPageCols+` WHERE p.id = ? AND p.tenant_id = ? LIMIT 1`, id, tenantID)
	return row, err
}

func (r *Repository) ListPages(ctx context.Context, tenantID int64, q ListPagesQuery, cur *PageCursor) ([]DashboardPageRow, int, error) {
	where, args := pageFilters(tenantID, q)
	whereSQL := strings.Join(where, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM optikk.dashboard_pages p WHERE " + whereSQL
	if err := dbutil.GetSQL(ctx, r.db, "dashboards.CountPages", &total, countSQL, args...); err != nil {
		return nil, 0, err
	}

	listWhere := whereSQL
	listArgs := slices.Clip(args)
	order := "p.is_favorite DESC, COALESCE(p.updated_at, p.created_at) DESC, p.id DESC"
	if q.ByName {
		order = "p.name,p.id"
		if cur != nil {
			listWhere += " AND (p.name,p.id) > (?,?)"
			listArgs = append(listArgs, cur.Name, cur.ID)
		}
	} else if cur != nil {
		sortAt := cur.Timestamp.UTC()
		listWhere += " AND (p.is_favorite < ? OR (p.is_favorite = ? AND (COALESCE(p.updated_at, p.created_at) < ? OR (COALESCE(p.updated_at, p.created_at) = ? AND p.id < ?))))"
		listArgs = append(listArgs, cur.IsFavorite, cur.IsFavorite, sortAt, sortAt, cur.ID)
	}
	listArgs = append(listArgs, q.Limit+1)
	listSQL := "SELECT " + selectPageCols + " WHERE " + listWhere + " ORDER BY " + order + " LIMIT ?"

	var rows []DashboardPageRow
	if err := dbutil.SelectSQL(ctx, r.db, "dashboards.ListPages", &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *Repository) tagCounts(ctx context.Context, tenantID int64) (map[string]int, error) {
	var rows []struct {
		Tag string
		N   int
	}
	err := dbutil.SelectSQL(ctx, r.db, "dashboards.tagCounts", &rows, `SELECT BINARY t.tag AS tag,COUNT(DISTINCT p.id) AS n
 FROM optikk.dashboard_pages p CROSS JOIN JSON_TABLE(p.tags_json,'$[*]' COLUMNS(tag TEXT PATH '$')) t
 WHERE p.tenant_id=? AND t.tag IS NOT NULL GROUP BY BINARY t.tag`, tenantID)
	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		counts[r.Tag] = r.N
	}
	return counts, err
}

func pageFilters(tenantID int64, q ListPagesQuery) ([]string, []any) {
	where := []string{"p.tenant_id = ?"}
	args := []any{tenantID}
	if q.OwnerID != nil {
		where = append(where, "p.created_by_user_id=?")
		args = append(args, *q.OwnerID)
	}
	if q.Search != "" {
		where = append(where, "p.name LIKE ?")
		args = append(args, filterutil.LikeSubstringPattern(q.Search))
	}
	if q.Favorite {
		where = append(where, "p.is_favorite = 1")
	}
	if q.Tag != "" {
		where = append(where, "JSON_CONTAINS(p.tags_json, JSON_QUOTE(?))")
		args = append(args, q.Tag)
	}
	return where, args
}

type widgetInsertArgs struct {
	PageID   int64
	TenantID int64
	SpecJSON []byte
	Position int
}

const selectWidgetCols = `
  id, page_id, tenant_id, spec_json, position, created_at, updated_at
`

func (r *Repository) ListWidgets(ctx context.Context, pageID, tenantID int64) ([]DashboardRow, error) {
	var rows []DashboardRow
	err := dbutil.SelectSQL(ctx, r.db, "dashboards.ListWidgets", &rows,
		`SELECT `+selectWidgetCols+` FROM optikk.dashboards
		WHERE page_id = ? AND tenant_id = ?
		ORDER BY position ASC, id ASC`, pageID, tenantID)
	return rows, err
}

func (r *Repository) GetWidgetByID(ctx context.Context, id, pageID, tenantID int64) (DashboardRow, error) {
	var row DashboardRow
	err := dbutil.GetSQL(ctx, r.db, "dashboards.GetWidgetByID", &row,
		`SELECT `+selectWidgetCols+` FROM optikk.dashboards
		WHERE id = ? AND page_id = ? AND tenant_id = ? LIMIT 1`, id, pageID, tenantID)
	return row, err
}

const insertWidget = `
INSERT INTO optikk.dashboards
  (page_id, tenant_id, spec_json, position, created_at)
VALUES
  (?, ?, ?, ?, ?)
`

func (r *Repository) CreateWidget(ctx context.Context, row widgetInsertArgs) (int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.GetContext(ctx, &n, "SELECT id FROM optikk.dashboard_pages WHERE id = ? AND tenant_id = ? FOR UPDATE", row.PageID, row.TenantID); err != nil {
		return 0, err
	}
	if err := tx.GetContext(ctx, &n, "SELECT COUNT(*) FROM optikk.dashboards WHERE page_id = ? AND tenant_id = ?", row.PageID, row.TenantID); err != nil {
		return 0, err
	}
	if n >= maxWidgetsPerPage {
		return 0, invalid("page already has the maximum of %d widgets", maxWidgetsPerPage)
	}
	res, err := tx.ExecContext(ctx, insertWidget,
		row.PageID, row.TenantID, row.SpecJSON, row.Position, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

const updateWidget = `
UPDATE optikk.dashboards
   SET spec_json = ?, position = ?, updated_at = ?
 WHERE id = ? AND page_id = ? AND tenant_id = ?
`

func (r *Repository) UpdateWidget(ctx context.Context, id int64, row widgetInsertArgs) error {
	return dbutil.ExecMatched(ctx, r.db, "dashboards.UpdateWidget", updateWidget,
		row.SpecJSON, row.Position, time.Now().UTC(),
		id, row.PageID, row.TenantID)
}

func (r *Repository) DeleteWidget(ctx context.Context, id, pageID, tenantID int64) error {
	return dbutil.ExecMatched(ctx, r.db, "dashboards.DeleteWidget",
		`DELETE FROM optikk.dashboards WHERE id = ? AND page_id = ? AND tenant_id = ?`,
		id, pageID, tenantID)
}
