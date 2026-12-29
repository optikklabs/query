package hostdetail

import "github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"

type SeriesPoint = seriesgroup.Point

type HostOverview struct {
	Host             string     `json:"host"`
	LastSeenMs       *int64     `json:"lastSeenMs"`
	Environments     []string   `json:"environments"`
	Namespaces       []string   `json:"namespaces"`
	CPUPct           *float64   `json:"cpuPct"`
	MemoryPct        *float64   `json:"memoryPct"`
	DiskPct          *float64   `json:"diskPct"`
	Load1m           *float64   `json:"load1m"`
	Load5m           *float64   `json:"load5m"`
	Load15m          *float64   `json:"load15m"`
	ProcessCount     *float64   `json:"processCount"`
	AvailableMetrics []string   `json:"availableMetrics"`
	About            *HostAbout `json:"about,omitempty"`
}

type HostAbout struct {
	OSType        string `json:"osType,omitempty"`
	OSDescription string `json:"osDescription,omitempty"`
	Arch          string `json:"arch,omitempty"`
	HostID        string `json:"hostId,omitempty"`
	CloudProvider string `json:"cloudProvider,omitempty"`
	CloudPlatform string `json:"cloudPlatform,omitempty"`
	CloudRegion   string `json:"cloudRegion,omitempty"`
	CloudZone     string `json:"cloudZone,omitempty"`
	K8SNodeName   string `json:"k8sNodeName,omitempty"`
}
