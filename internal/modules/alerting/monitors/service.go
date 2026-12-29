package monitors

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"github.com/optikklabs/query/internal/infra/cursor"
	dbutil "github.com/optikklabs/query/internal/infra/database"
	"github.com/optikklabs/query/internal/modules/alerting/shared/expr"
	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/modules/alerting/shared/query"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/filterutil"
	"github.com/optikklabs/query/internal/shared/metricquery"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo *Repository
	db   clickhouse.Conn
}

func NewService(repo *Repository, db clickhouse.Conn) *Service {
	return &Service{repo: repo, db: db}
}

var ErrNotFound = errorcode.NotFoundError{Msg: "monitor not found"}

func (s *Service) Create(ctx context.Context, tenantID, userID int64, req CreateMonitorRequest) (MonitorResponse, error) {
	row, err := s.buildMonitorRow(ctx, tenantID, userID, req)
	if err != nil {
		return MonitorResponse{}, err
	}
	id, err := s.repo.Create(ctx, row)
	if err != nil {
		return MonitorResponse{}, err
	}
	return s.GetByID(ctx, tenantID, id)
}

func (s *Service) Update(ctx context.Context, tenantID, userID, id int64, req UpdateMonitorRequest) (MonitorResponse, error) {
	row, err := s.buildMonitorRow(ctx, tenantID, userID, req)
	if err != nil {
		return MonitorResponse{}, err
	}
	if err := s.repo.Update(ctx, id, row); err != nil {
		return MonitorResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return s.GetByID(ctx, tenantID, id)
}

func (s *Service) Delete(ctx context.Context, tenantID, id int64) error {
	return dbutil.NoRowsAs(s.repo.Delete(ctx, id, tenantID), ErrNotFound)
}

func (s *Service) GetByID(ctx context.Context, tenantID, id int64) (MonitorResponse, error) {
	row, state, err := s.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return MonitorResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	return toResponse(row, state), nil
}

func (s *Service) List(ctx context.Context, tenantID int64, q ListQuery) (MonitorListResponse, error) {
	cur, err := cursor.Decode[MonitorCursor](q.Cursor)
	if err != nil {
		return MonitorListResponse{}, err
	}
	rows, err := s.repo.List(ctx, tenantID, q, cur)
	if err != nil {
		return MonitorListResponse{}, err
	}
	rows, pageInfo := cursor.Paginate(rows, q.Limit, func(r models.MonitorWithStateRow) string {
		return cursor.Encode(MonitorCursor{Timestamp: r.CreatedAt.UTC(), ID: r.ID})
	})
	// Counts back the status tabs, so they ignore the tab filters.
	tabless := q
	tabless.Statuses, tabless.Muted = nil, nil
	counts, err := s.repo.Count(ctx, tenantID, tabless)
	if err != nil {
		return MonitorListResponse{}, err
	}
	items := make([]MonitorResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toResponse(row.MonitorRow, row.MonitorStateRow))
	}
	return MonitorListResponse{Results: items, Counts: counts, PageInfo: pageInfo}, nil
}

func (s *Service) buildMonitorRow(ctx context.Context, tenantID, userID int64, req CreateMonitorRequest) (models.MonitorRow, error) {
	name, priority, evalEvery, err := validateCreateRequest(req)
	if err != nil {
		return models.MonitorRow{}, err
	}
	if req.Type == "metric" {
		metric := req.Query.Metric
		metric.Metric = strings.TrimSpace(metric.Metric)
		end := time.Now().UnixMilli()
		kinds, err := metricquery.ResolveMetricKinds(ctx, s.db, tenantID, end-int64(metric.WindowSec)*1000, end, []string{metric.Metric})
		if err != nil {
			return models.MonitorRow{}, err
		}
		// Allow provisioning before the first sample. Validate known types at write time.
		if kind, ok := kinds[metric.Metric]; ok {
			if _, _, err := kind.Resolve(metric.Aggregation); err != nil {
				return models.MonitorRow{}, errorcode.ValidationError{Msg: err.Error()}
			}
		}
	}
	row := models.MonitorRow{
		TenantID:        tenantID,
		Name:            name,
		Type:            req.Type,
		Priority:        priority,
		Scope:           req.Scope,
		Query:           req.Query,
		Conditions:      req.Conditions,
		Notify:          req.Notify,
		Tags:            req.Tags,
		EvalEverySec:    evalEvery,
		CreatedByUserID: sql.NullInt64{Valid: true, Int64: userID},
	}
	if msg := strings.TrimSpace(req.MessageBody); msg != "" {
		row.MessageBody = sql.NullString{Valid: true, String: msg}
	}
	if url := strings.TrimSpace(req.RunbookURL); url != "" {
		row.RunbookURL = sql.NullString{Valid: true, String: url}
	}
	if req.RenotifyEverySec != nil && *req.RenotifyEverySec > 0 {
		row.RenotifyEverySec = sql.NullInt64{Valid: true, Int64: int64(*req.RenotifyEverySec)}
	}
	return row, nil
}

func validateCreateRequest(req CreateMonitorRequest) (name, priority string, evalEvery int, err error) {
	name = strings.TrimSpace(req.Name)
	if name == "" {
		return "", "", 0, errorcode.ValidationError{Msg: "name is required"}
	}
	if !models.IsValidType(req.Type) {
		return "", "", 0, errorcode.ValidationError{Msg: fmt.Sprintf("type must be one of %v", models.SupportedMonitorTypes)}
	}
	priority = req.Priority
	if !models.IsValidPriority(priority) {
		return "", "", 0, errorcode.ValidationError{Msg: fmt.Sprintf("priority must be one of %v", models.SupportedPriorities)}
	}
	if err := validateQueryForType(req.Type, req.Query); err != nil {
		return "", "", 0, err
	}
	if _, _, err := query.CompileScope(req.Type, req.Scope, nil); err != nil {
		return "", "", 0, errorcode.ValidationError{Msg: err.Error()}
	}
	if err := validateConditions(req.Conditions); err != nil {
		return "", "", 0, err
	}
	if req.EvalEverySec <= 0 {
		return "", "", 0, errorcode.ValidationError{Msg: "evalEverySec must be positive"}
	}
	return name, priority, req.EvalEverySec, nil
}

func validateQueryForType(t string, q models.MonitorQuery) error {
	switch t {
	case "metric":
		return validateMetricQuery(q.Metric)
	case "apm":
		return validateAPMQuery(q.APM)
	default: // "log"
		if q.Log == nil || strings.TrimSpace(q.Log.Query) == "" {
			return errorcode.ValidationError{Msg: "log query requires query.log.query"}
		}
		return validateWindow(q.Log.WindowSec, 1)
	}
}

func validateMetricQuery(q *models.MetricQuery) error {
	if q == nil || strings.TrimSpace(q.Metric) == "" {
		return errorcode.ValidationError{Msg: "metric query requires query.metric.metric"}
	}
	if err := (&metricquery.Filters{MetricName: q.Metric, Aggregation: q.Aggregation}).Validate(); err != nil {
		return errorcode.ValidationError{Msg: err.Error()}
	}
	return validateWindow(q.WindowSec, 60)
}

func validateAPMQuery(q *models.APMQuery) error {
	if q == nil || strings.TrimSpace(q.Service) == "" {
		return errorcode.ValidationError{Msg: "apm query requires query.apm.service"}
	}
	switch q.Track {
	case "errors", "hits", "latency":
	default:
		return errorcode.ValidationError{Msg: "unsupported apm track"}
	}
	return validateWindow(q.WindowSec, 60)
}

// maxWindowSec bounds the evaluation window a monitor queries.
const maxWindowSec = 24 * 60 * 60

func validateWindow(windowSec, grain int) error {
	if windowSec%grain != 0 {
		return errorcode.ValidationError{Msg: "windowSec must use whole minutes"}
	}
	if windowSec <= 0 || windowSec > maxWindowSec {
		return errorcode.ValidationError{Msg: fmt.Sprintf("query windowSec must be between 1 and %d", maxWindowSec)}
	}
	return nil
}

func validateConditions(c models.Conditions) error {
	if !models.IsValidComparator(c.Comparator) {
		return errorcode.ValidationError{Msg: "conditions.comparator must be above, below, or equal"}
	}
	if c.AlertThreshold == nil {
		return errorcode.ValidationError{Msg: "conditions.alertThreshold is required"}
	}
	if c.NoDataAfterSec < 0 {
		return errorcode.ValidationError{Msg: "conditions.noDataAfterSec must not be negative"}
	}
	if !slices.Contains(models.NoDataResolutions, c.NoDataAs) {
		return errorcode.ValidationError{Msg: "conditions.noDataAs must be no_data, alert, or ok"}
	}
	return nil
}

var ErrNotAlerting = errorcode.ConflictError{Msg: "monitor is not currently alerting"}

func (s *Service) Ack(ctx context.Context, tenantID, userID, id int64) error {
	return dbutil.NoRowsAs(s.repo.Ack(ctx, id, tenantID, userID, time.Now().UTC()), ErrNotAlerting)
}

// Mute silences notifications for durationSec.
func (s *Service) Mute(ctx context.Context, tenantID, id int64, durationSec int) error {
	if durationSec <= 0 {
		return errorcode.ValidationError{Msg: "durationSec must be positive"}
	}
	until := sql.NullTime{Valid: true, Time: time.Now().UTC().Add(time.Duration(durationSec) * time.Second)}
	return dbutil.NoRowsAs(s.repo.Mute(ctx, id, tenantID, until), ErrNotFound)
}

func (s *Service) Unmute(ctx context.Context, tenantID, id int64) error {
	return dbutil.NoRowsAs(s.repo.Mute(ctx, id, tenantID, sql.NullTime{}), ErrNotFound)
}

// validWindow checks a trailing chart window in milliseconds.
func validWindow(windowMs int64) error {
	if windowMs <= 0 || windowMs > filterutil.MaxTimeRangeMs {
		return errorcode.ValidationError{Msg: "windowMs must be positive and at most 30 days"}
	}
	return nil
}

type TestResult struct {
	Value         *float64 `json:"value"`
	HasData       bool     `json:"hasData"`
	WouldDecideAs string   `json:"wouldDecideAs"`
	Threshold     *float64 `json:"threshold"`
}

// Test evaluates the monitor now and reports the status it would move to,
// without persisting anything.
func (s *Service) Test(ctx context.Context, tenantID, id int64, queries query.Registry) (TestResult, error) {
	row, state, err := s.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return TestResult{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	backend, err := queries.For(row.Type)
	if err != nil {
		return TestResult{}, err
	}
	now := time.Now().UTC()
	res, err := backend.Scalar(ctx, row, now)
	if err != nil {
		return TestResult{}, err
	}
	d := expr.Decide(state, row.Conditions, res.Value, res.HasData, row.RenotifyEverySec.Int64, now)
	result := TestResult{HasData: res.HasData, WouldDecideAs: d.NewStatus}
	if res.HasData {
		result.Value = &res.Value
		result.Threshold = new(expr.Threshold(row.Conditions, d))
	}
	return result, nil
}

type SeriesResponse struct {
	Points            []query.Point `json:"points"`
	AlertThreshold    *float64      `json:"alertThreshold"`
	WarnThreshold     *float64      `json:"warnThreshold"`
	RecoveryThreshold *float64      `json:"recoveryThreshold"`
}

func (s *Service) Series(ctx context.Context, tenantID, id int64, queries query.Registry, windowMs int64) (SeriesResponse, error) {
	if err := validWindow(windowMs); err != nil {
		return SeriesResponse{}, err
	}
	row, _, err := s.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return SeriesResponse{}, dbutil.NoRowsAs(err, ErrNotFound)
	}
	backend, err := queries.For(row.Type)
	if err != nil {
		return SeriesResponse{}, err
	}
	points, err := backend.Series(ctx, row, windowMs, time.Now().UTC())
	if err != nil {
		return SeriesResponse{}, err
	}
	cond := row.Conditions
	return SeriesResponse{
		Points:            nullable.OrEmpty(points),
		AlertThreshold:    cond.AlertThreshold,
		WarnThreshold:     cond.WarnThreshold,
		RecoveryThreshold: cond.RecoveryThreshold,
	}, nil
}

func (s *Service) Events(ctx context.Context, tenantID, id int64, limit int) ([]MonitorEventResponse, error) {
	rows, err := s.repo.Events(ctx, id, tenantID, limit)
	if err != nil {
		return nil, err
	}
	return toEventResponses(rows), nil
}

// Activity lists events since sinceMs; 0 means the last hour.
func (s *Service) Activity(ctx context.Context, tenantID int64, sinceMs int64, limit int) ([]MonitorEventResponse, error) {
	if sinceMs < 0 {
		return nil, errorcode.ValidationError{Msg: "since must not be negative"}
	}
	since := time.Now().UTC().Add(-time.Hour)
	if sinceMs > 0 {
		since = time.UnixMilli(sinceMs).UTC()
	}
	rows, err := s.repo.Activity(ctx, tenantID, since, limit)
	if err != nil {
		return nil, err
	}
	return toEventResponses(rows), nil
}

type StatusTimelineResponse struct {
	Bands       []StatusBand `json:"bands"`
	StartedAtMs int64        `json:"startedAtMs"`
	EndedAtMs   int64        `json:"endedAtMs"`
}

type StatusBand struct {
	Status      string `json:"status"`
	StartedAtMs int64  `json:"startedAtMs"`
	EndedAtMs   int64  `json:"endedAtMs"`
}

// StatusTimeline folds the monitor's events over the trailing window into
// contiguous status bands. The window opens in the status the last earlier
// event left the monitor in.
func (s *Service) StatusTimeline(ctx context.Context, tenantID, id int64, windowMs int64) (StatusTimelineResponse, error) {
	if err := validWindow(windowMs); err != nil {
		return StatusTimelineResponse{}, err
	}
	now := time.Now().UTC()
	since := now.Add(-time.Duration(windowMs) * time.Millisecond)
	monitor, err := s.GetByID(ctx, tenantID, id)
	if err != nil {
		return StatusTimelineResponse{}, err
	}
	if created := time.UnixMilli(monitor.CreatedAtMs); created.After(since) {
		since = created
	}
	prevKind, err := s.repo.LastEventKindBefore(ctx, id, tenantID, since)
	if err != nil {
		return StatusTimelineResponse{}, err
	}
	rows, err := s.repo.StatusTimelineRows(ctx, id, tenantID, since)
	if err != nil {
		return StatusTimelineResponse{}, err
	}
	initial := eventStatus(prevKind)
	// Legacy healthy monitors may have no events. Only the last successful
	// observation is known, so never backfill OK across the whole window.
	if prevKind == "" && len(rows) == 0 && monitor.LastEvaluatedAtMs != nil {
		observed := time.UnixMilli(*monitor.LastEvaluatedAtMs)
		if observed.After(since) {
			since = observed
		}
		initial = monitor.Status
	}
	return StatusTimelineResponse{
		Bands:       buildBands(initial, rows, since, now),
		StartedAtMs: since.UnixMilli(),
		EndedAtMs:   now.UnixMilli(),
	}, nil
}

func eventStatus(kind string) string {
	switch kind {
	case models.EventTriggered:
		return models.StatusAlert
	case models.EventWarning:
		return models.StatusWarn
	case models.EventNoData:
		return models.StatusNoData
	case models.EventRecovered:
		return models.StatusOK
	}
	return "unevaluated"
}

func buildBands(initial string, events []models.MonitorEventRow, start, end time.Time) []StatusBand {
	bands := make([]StatusBand, 0, len(events)+1)
	at := start
	current := initial
	for _, e := range events {
		if e.StartedAt.Before(at) {
			continue
		}
		if e.StartedAt.After(at) {
			bands = append(bands, StatusBand{Status: current, StartedAtMs: at.UnixMilli(), EndedAtMs: e.StartedAt.UnixMilli()})
		}
		current = eventStatus(e.Kind)
		at = e.StartedAt
	}
	if at.Before(end) {
		bands = append(bands, StatusBand{Status: current, StartedAtMs: at.UnixMilli(), EndedAtMs: end.UnixMilli()})
	}
	return bands
}
