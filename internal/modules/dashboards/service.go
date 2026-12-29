package dashboards

import (
	"context"
	"database/sql"
	"strings"

	"github.com/optikklabs/query/internal/infra/cursor"
	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

var ErrNotFound = errorcode.NotFoundError{Msg: "dashboard not found"}

func (s *Service) CreatePage(ctx context.Context, tenantID, userID int64, req CreatePageRequest) (DashboardPageResponse, error) {
	args, err := buildPageArgs(tenantID, userID, req)
	if err != nil {
		return DashboardPageResponse{}, err
	}
	if len(req.Widgets) > maxWidgetsPerPage {
		return DashboardPageResponse{}, invalid("maximum of %d widgets", maxWidgetsPerPage)
	}
	for _, widget := range req.Widgets {
		if err := validateWidget(widget.Spec); err != nil {
			return DashboardPageResponse{}, err
		}
	}
	id, err := s.repo.CreatePage(ctx, args, req.Widgets)
	if err != nil {
		return DashboardPageResponse{}, err
	}
	return s.GetPage(ctx, tenantID, id)
}

func (s *Service) UpdatePage(ctx context.Context, tenantID, _, id int64, req UpdatePageRequest) (DashboardPageResponse, error) {
	if req == (UpdatePageRequest{}) {
		return DashboardPageResponse{}, invalid("provide at least one page field")
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		return DashboardPageResponse{}, invalid("name is required")
	}
	if err := s.repo.UpdatePage(ctx, id, tenantID, req); err != nil {
		return DashboardPageResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return s.GetPage(ctx, tenantID, id)
}

func (s *Service) DeletePage(ctx context.Context, tenantID, id int64) error {
	return dbutil.NoRowsAs(s.repo.DeletePage(ctx, id, tenantID), ErrNotFound)
}

func (s *Service) GetPage(ctx context.Context, tenantID, id int64) (DashboardPageResponse, error) {
	row, err := s.repo.GetPageByID(ctx, id, tenantID)
	if err != nil {
		return DashboardPageResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return toPageResponse(row), nil
}

func (s *Service) GetPageDetail(ctx context.Context, tenantID, id int64) (DashboardPageDetailResponse, error) {
	page, err := s.GetPage(ctx, tenantID, id)
	if err != nil {
		return DashboardPageDetailResponse{}, err
	}
	rows, err := s.repo.ListWidgets(ctx, id, tenantID)
	if err != nil {
		return DashboardPageDetailResponse{}, err
	}
	widgets := make([]WidgetResponse, 0, len(rows))
	for _, row := range rows {
		widgets = append(widgets, toWidgetResponse(row))
	}
	return DashboardPageDetailResponse{DashboardPageResponse: page, Widgets: widgets}, nil
}

func (s *Service) ListPages(ctx context.Context, tenantID int64, q ListPagesQuery) (DashboardPageListResponse, error) {
	cur, err := cursor.Decode[PageCursor](q.Cursor)
	if err != nil {
		return DashboardPageListResponse{}, err
	}
	rows, total, err := s.repo.ListPages(ctx, tenantID, q, cur)
	if err != nil {
		return DashboardPageListResponse{}, err
	}
	rows, pageInfo := cursor.Paginate(rows, q.Limit, func(row DashboardPageRow) string {
		sortAt := row.CreatedAt
		if row.UpdatedAt.Valid {
			sortAt = row.UpdatedAt.Time
		}
		return cursor.Encode(PageCursor{
			Name: row.Name, IsFavorite: row.IsFavorite,
			Timestamp: sortAt.UTC(),
			ID:        row.ID,
		})
	})
	items := make([]DashboardPageResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPageResponse(row))
	}
	res := DashboardPageListResponse{Results: items, Total: total, PageInfo: pageInfo}
	if q.IncludeTags && cur == nil {
		res.TagCounts, err = s.repo.tagCounts(ctx, tenantID)
	}
	return res, err
}

func (s *Service) CreateWidget(ctx context.Context, tenantID, pageID int64, req CreateWidgetRequest) (WidgetResponse, error) {
	args, err := buildWidgetArgs(tenantID, pageID, req)
	if err != nil {
		return WidgetResponse{}, err
	}
	id, err := s.repo.CreateWidget(ctx, args)
	if err != nil {
		return WidgetResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return s.getWidget(ctx, tenantID, pageID, id)
}

func (s *Service) UpdateWidget(ctx context.Context, tenantID, pageID, widgetID int64, req UpdateWidgetRequest) (WidgetResponse, error) {
	args, err := buildWidgetArgs(tenantID, pageID, req)
	if err != nil {
		return WidgetResponse{}, err
	}
	if err := s.repo.UpdateWidget(ctx, widgetID, args); err != nil {
		return WidgetResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return s.getWidget(ctx, tenantID, pageID, widgetID)
}

func (s *Service) DeleteWidget(ctx context.Context, tenantID, pageID, widgetID int64) error {
	return dbutil.NoRowsAs(s.repo.DeleteWidget(ctx, widgetID, pageID, tenantID), ErrNotFound)
}

func (s *Service) getWidget(ctx context.Context, tenantID, pageID, widgetID int64) (WidgetResponse, error) {
	row, err := s.repo.GetWidgetByID(ctx, widgetID, pageID, tenantID)
	if err != nil {
		return WidgetResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return toWidgetResponse(row), nil
}

func buildPageArgs(tenantID, userID int64, req CreatePageRequest) (pageInsertArgs, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return pageInsertArgs{}, errorcode.ValidationError{Msg: "name is required"}
	}
	icon := strings.TrimSpace(req.Icon)
	if icon == "" {
		icon = "layout-grid"
	}
	iconColor := strings.TrimSpace(req.IconColor)
	if iconColor == "" {
		iconColor = "primary"
	}
	args := pageInsertArgs{
		TenantID:        tenantID,
		Name:            name,
		Icon:            icon,
		IconColor:       iconColor,
		Tags:            req.Tags,
		IsFavorite:      req.IsFavorite,
		CreatedByUserID: sql.NullInt64{Valid: true, Int64: userID},
	}
	if desc := strings.TrimSpace(req.Description); desc != "" {
		args.Description = sql.NullString{Valid: true, String: desc}
	}
	return args, nil
}

func buildWidgetArgs(tenantID, pageID int64, req CreateWidgetRequest) (widgetInsertArgs, error) {
	if err := validateWidget(req.Spec); err != nil {
		return widgetInsertArgs{}, err
	}
	return widgetInsertArgs{
		PageID:   pageID,
		TenantID: tenantID,
		SpecJSON: []byte(req.Spec),
		Position: req.Position,
	}, nil
}
