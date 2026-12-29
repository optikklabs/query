package dashboards

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/nullable"
	"github.com/optikklabs/query/internal/shared/sqljson"
)

type DashboardPageRow struct {
	ID              int64              `db:"id"`
	TenantID        int64              `db:"tenant_id"`
	Name            string             `db:"name"`
	Description     sql.NullString     `db:"description"`
	Icon            string             `db:"icon"`
	IconColor       string             `db:"icon_color"`
	Tags            sqljson.StringList `db:"tags_json"`
	IsFavorite      bool               `db:"is_favorite"`
	CreatedByUserID sql.NullInt64      `db:"created_by_user_id"`
	CreatedAt       time.Time          `db:"created_at"`
	UpdatedAt       sql.NullTime       `db:"updated_at"`
	WidgetCount     int                `db:"widget_count"`
	OwnerName       sql.NullString     `db:"owner_name"`
}

type DashboardRow struct {
	ID        int64        `db:"id"`
	PageID    int64        `db:"page_id"`
	TenantID  int64        `db:"tenant_id"`
	SpecJSON  []byte       `db:"spec_json"`
	Position  int          `db:"position"`
	CreatedAt time.Time    `db:"created_at"`
	UpdatedAt sql.NullTime `db:"updated_at"`
}

type Owner struct {
	Name     string `json:"name"`
	Initials string `json:"initials"`
}

type PageCursor struct {
	Name       string    `json:"name,omitempty"`
	IsFavorite bool      `json:"isFavorite"`
	Timestamp  time.Time `json:"ts"`
	ID         int64     `json:"id"`
}

type DashboardPageResponse struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	IconColor   string   `json:"iconColor"`
	Tags        []string `json:"tags"`
	IsFavorite  bool     `json:"isFavorite"`
	WidgetCount int      `json:"widgetCount"`
	Owner       *Owner   `json:"owner"`
	CreatedAtMs int64    `json:"createdAtMs"`
	UpdatedAtMs *int64   `json:"updatedAtMs"`
}

type DashboardPageListResponse struct {
	TagCounts map[string]int          `json:"tagCounts,omitempty"`
	Results   []DashboardPageResponse `json:"results"`
	Total     int                     `json:"total"`
	PageInfo  contracts.PageInfo      `json:"pageInfo"`
}

type WidgetResponse struct {
	ID          int64           `json:"id"`
	PageID      int64           `json:"pageId"`
	Spec        json.RawMessage `json:"spec"`
	Position    int             `json:"position"`
	CreatedAtMs int64           `json:"createdAtMs"`
	UpdatedAtMs *int64          `json:"updatedAtMs"`
}

type DashboardPageDetailResponse struct {
	DashboardPageResponse
	Widgets []WidgetResponse `json:"widgets"`
}

func toPageResponse(row DashboardPageRow) DashboardPageResponse {
	out := DashboardPageResponse{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description.String,
		Icon:        row.Icon,
		IconColor:   row.IconColor,
		Tags:        nullable.OrEmpty(row.Tags),
		IsFavorite:  row.IsFavorite,
		WidgetCount: row.WidgetCount,
		CreatedAtMs: row.CreatedAt.UnixMilli(),
		UpdatedAtMs: nullable.UnixMsPtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
	}
	if name := strings.TrimSpace(row.OwnerName.String); row.OwnerName.Valid && name != "" {
		out.Owner = &Owner{Name: name, Initials: initials(name)}
	}
	return out
}

func toWidgetResponse(row DashboardRow) WidgetResponse {
	return WidgetResponse{
		ID:          row.ID,
		PageID:      row.PageID,
		Spec:        json.RawMessage(row.SpecJSON),
		Position:    row.Position,
		CreatedAtMs: row.CreatedAt.UnixMilli(),
		UpdatedAtMs: nullable.UnixMsPtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
	}
}

func initials(name string) string {
	var out []rune
	for field := range strings.FieldsSeq(name) {
		for _, r := range field {
			out = append(out, unicode.ToUpper(r))
			break
		}
		if len(out) == 2 {
			break
		}
	}
	return string(out)
}
