package dispatch

import (
	"context"

	models "github.com/optikklabs/query/internal/modules/alerting/shared/models"
)

type UnsupportedChannelTypeError struct {
	Type string
}

func (e UnsupportedChannelTypeError) Error() string {
	return "unsupported notification channel type: " + e.Type
}

type Dispatcher struct {
	slack *SlackWebhook
}

func NewDefaultDispatcher() *Dispatcher {
	return &Dispatcher{
		slack: NewSlackWebhook(),
	}
}

func (d *Dispatcher) Dispatch(ctx context.Context, ch models.ChannelRow, p Payload) error {
	if ch.Type == "slack" {
		return d.slack.Send(ctx, ch, p)
	}
	return UnsupportedChannelTypeError{Type: ch.Type}
}

// Payload is the channel-agnostic content of one monitor notification.
type Payload struct {
	Missing      bool    `json:"missing"`
	MonitorName  string  `json:"monitorName"`
	Priority     string  `json:"priority"`
	Transition   string  `json:"transition"` // "prev->new" status change, e.g. "ok->alert"
	Status       string  `json:"status"`
	Value        float64 `json:"value"`
	Threshold    float64 `json:"threshold"`
	ScopeSummary string  `json:"scopeSummary"`
	Message      string  `json:"message"`
	IsAlert      bool    `json:"isAlert"`
	IsWarning    bool    `json:"isWarning"`
	IsRecovery   bool    `json:"isRecovery"`
}
