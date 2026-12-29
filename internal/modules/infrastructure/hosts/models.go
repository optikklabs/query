package hosts

type HostStatus string

const (
	HostHealthy HostStatus = "healthy"
	HostWarn    HostStatus = "warn"
	HostError   HostStatus = "error"
)

const (
	SubsystemKafka    = "kafka"
	SubsystemDatabase = "database"
	SubsystemOther    = "other"
)

type Host struct {
	Host string `json:"host"`

	// CPU, Mem and Disk are utilization percentages, null when the host did
	// not report them; Saturation is the highest of those reported.
	Subsystem  string   `json:"subsystem"`
	CPU        *float64 `json:"cpu"`
	Mem        *float64 `json:"mem"`
	Disk       *float64 `json:"disk"`
	Saturation *float64 `json:"saturation"`

	Tone string `json:"tone"`

	Zone         string     `json:"zone,omitempty"`
	RPS          *float64   `json:"rps,omitempty"`
	ErrorRate    *float64   `json:"errorRate,omitempty"`
	P99Ms        *float64   `json:"p99Ms,omitempty"`
	Status       HostStatus `json:"status,omitempty"`
	LastSeenMs   *int64     `json:"lastSeenMs,omitempty"`
	RequestCount int64      `json:"requestCount,omitempty"`
	ErrorCount   int64      `json:"errorCount,omitempty"`
}
