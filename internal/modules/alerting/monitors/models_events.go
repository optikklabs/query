package monitors

import (
	"github.com/optikklabs/query/internal/shared/nullable"
)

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
