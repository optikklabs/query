package sessions

import (
	"time"

	"github.com/optikklabs/query/internal/shared/contracts"
)

type SessionsOverviewResponse struct {
	Sessions uint64 `json:"sessions"`
	// Averages are null when the window has no sessions.
	AvgTurns      *float64 `json:"avgTurns"`
	AvgDurationMs *float64 `json:"avgDurationMs"`
	AvgCost       *float64 `json:"avgCost"`
}

type Session struct {
	SessionID  string   `json:"sessionId"`
	Service    string   `json:"service"`
	UserID     string   `json:"userId"`
	Preview    string   `json:"preview"`
	Turns      uint64   `json:"turns"`
	DurationMs float64  `json:"durationMs"`
	Cost       *float64 `json:"cost"`
	AvgScore   *float64 `json:"avgScore"`
	LastSeenMs int64    `json:"lastSeenMs"`
}

type SessionsQueryRequest struct {
	StartMs int64 `json:"startMs"`
	EndMs   int64 `json:"endMs"`
	Limit   int   `json:"limit"`
}

type Turn struct {
	TraceID    string   `json:"traceId"`
	StartMs    int64    `json:"startMs"`
	DurationMs float64  `json:"durationMs"`
	Model      string   `json:"model"`
	UserText   string   `json:"userText"`
	OutputText string   `json:"outputText"`
	Cost       *float64 `json:"cost"`
}

type turnCursor struct {
	Timestamp time.Time `json:"ts"`
	TraceID   string    `json:"t"`
}

type SessionDetailResponse struct {
	PageInfo  contracts.PageInfo `json:"pageInfo"`
	SessionID string             `json:"sessionId"`
	Service   string             `json:"service"`
	UserID    string             `json:"userId"`
	Turns     []Turn             `json:"turns"`
}

type sessionRow struct {
	SessionID  string    `ch:"session_id"`
	Service    string    `ch:"service"`
	UserID     string    `ch:"user_id"`
	Preview    string    `ch:"preview"`
	Turns      uint64    `ch:"turns"`
	DurationMs float64   `ch:"duration_ms"`
	Cost       *float64  `ch:"cost"`
	LastTs     time.Time `ch:"last_ts"`
}

type overviewRow struct {
	Sessions   uint64   `ch:"sessions"`
	Turns      uint64   `ch:"turns"`
	DurationMs float64  `ch:"duration_ms"`
	Cost       *float64 `ch:"cost"`
}

type identityRow struct {
	Service string `ch:"service"`
	UserID  string `ch:"user_id"`
}

type turnRow struct {
	TraceID    string    `ch:"trace_id"`
	Start      time.Time `ch:"start_ts"`
	DurationMs float64   `ch:"duration_ms"`
	Model      string    `ch:"model"`
	UserText   string    `ch:"user_text"`
	OutputText string    `ch:"output_text"`
	Cost       *float64  `ch:"cost"`
}
