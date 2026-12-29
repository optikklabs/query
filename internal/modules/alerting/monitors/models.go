package monitors

import (
	"time"

	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type MonitorCursor struct {
	Timestamp time.Time `json:"ts"`
	ID        int64     `json:"id"`
}

type MonitorResponse struct {
	ID                int64                `json:"id"`
	Name              string               `json:"name"`
	Type              string               `json:"type"`
	Priority          string               `json:"priority"`
	Status            string               `json:"status"`
	CurrentValue      *float64             `json:"currentValue"`
	Scope             models.Scope         `json:"scope"`
	Query             models.MonitorQuery  `json:"query"`
	Conditions        models.Conditions    `json:"conditions"`
	Notify            models.NotifyTargets `json:"notify"`
	MessageBody       string               `json:"messageBody"`
	RunbookURL        string               `json:"runbookUrl"`
	Tags              []string             `json:"tags"`
	EvalEverySec      int                  `json:"evalEverySec"`
	RenotifyEverySec  *int                 `json:"renotifyEverySec"`
	MutedUntilMs      *int64               `json:"mutedUntilMs"`
	Active            bool                 `json:"active"`
	AckedByUserID     *int64               `json:"ackedByUserId"`
	AckedAtMs         *int64               `json:"ackedAtMs"`
	LastEvaluatedAtMs *int64               `json:"lastEvaluatedAtMs"`
	TriggeredAtMs     *int64               `json:"triggeredAtMs"`
	CreatedAtMs       int64                `json:"createdAtMs"`
	UpdatedAtMs       *int64               `json:"updatedAtMs"`
}

type MonitorListResponse struct {
	Results  []MonitorResponse  `json:"results"`
	Counts   StatusCounts       `json:"counts"`
	PageInfo contracts.PageInfo `json:"pageInfo"`
}

type StatusCounts struct {
	Alert  int `json:"alert" db:"alert"`
	Warn   int `json:"warn" db:"warn"`
	OK     int `json:"ok" db:"ok"`
	NoData int `json:"noData" db:"no_data"`
	Muted  int `json:"muted" db:"muted"`
	Total  int `json:"total" db:"total"`
}

func toResponse(row models.MonitorRow, state models.MonitorStateRow) MonitorResponse {
	return MonitorResponse{
		ID:                row.ID,
		Name:              row.Name,
		Type:              row.Type,
		Priority:          row.Priority,
		Status:            state.Status,
		CurrentValue:      nullable.Ptr(state.CurrentValue.Float64, state.CurrentValue.Valid),
		Scope:             row.Scope,
		Query:             row.Query,
		Conditions:        row.Conditions,
		Notify:            row.Notify,
		MessageBody:       row.MessageBody.String,
		RunbookURL:        row.RunbookURL.String,
		Tags:              nullable.OrEmpty(row.Tags),
		EvalEverySec:      row.EvalEverySec,
		RenotifyEverySec:  nullable.Ptr(int(row.RenotifyEverySec.Int64), row.RenotifyEverySec.Valid),
		MutedUntilMs:      nullable.UnixMsPtr(row.MutedUntil.Time, row.MutedUntil.Valid),
		Active:            row.Active,
		CreatedAtMs:       row.CreatedAt.UnixMilli(),
		UpdatedAtMs:       nullable.UnixMsPtr(row.UpdatedAt.Time, row.UpdatedAt.Valid),
		AckedByUserID:     nullable.Ptr(state.AckedByUserID.Int64, state.AckedByUserID.Valid),
		AckedAtMs:         nullable.UnixMsPtr(state.AckedAt.Time, state.AckedAt.Valid),
		LastEvaluatedAtMs: nullable.UnixMsPtr(state.LastEvaluatedAt.Time, state.LastEvaluatedAt.Valid),
		TriggeredAtMs:     nullable.UnixMsPtr(state.TriggeredAt.Time, state.TriggeredAt.Valid),
	}
}

type MonitorEventResponse struct {
	ID          int64    `json:"id"`
	MonitorID   int64    `json:"monitorId"`
	MonitorName string   `json:"monitorName"`
	Kind        string   `json:"kind"`
	Value       *float64 `json:"value"`
	Threshold   *float64 `json:"threshold"`
	PeakValue   *float64 `json:"peakValue"`
	ResolvedBy  string   `json:"resolvedBy"`
	Note        string   `json:"note"`
	StartedAtMs int64    `json:"startedAtMs"`
	EndedAtMs   *int64   `json:"endedAtMs"`
}

func toEventResponses(rows []EventRow) []MonitorEventResponse {
	out := make([]MonitorEventResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, MonitorEventResponse{
			ID:          r.ID,
			MonitorID:   r.MonitorID,
			MonitorName: r.MonitorName,
			Kind:        r.Kind,
			Value:       nullable.Ptr(r.Value.Float64, r.Value.Valid),
			Threshold:   nullable.Ptr(r.Threshold.Float64, r.Threshold.Valid),
			PeakValue:   nullable.Ptr(r.PeakValue.Float64, r.PeakValue.Valid),
			ResolvedBy:  r.ResolvedBy.String,
			Note:        r.Note.String,
			StartedAtMs: r.StartedAt.UnixMilli(),
			EndedAtMs:   nullable.UnixMsPtr(r.EndedAt.Time, r.EndedAt.Valid),
		})
	}
	return out
}
