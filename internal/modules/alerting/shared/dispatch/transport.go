package dispatch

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
