package infrastructure

import (
	infrav1 "github.com/optikklabs/proto/gen/go/optikk/query/infra/v1"
	"github.com/optikklabs/query/internal/modules/infrastructure/containerdetail"
	"github.com/optikklabs/query/internal/modules/infrastructure/fleet"
	"github.com/optikklabs/query/internal/modules/infrastructure/hostdetail"
	"github.com/optikklabs/query/internal/modules/infrastructure/hosts"
	"github.com/optikklabs/query/internal/modules/infrastructure/nodes"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"
)

func toProtoHosts(rows []hosts.Host) *infrav1.ListHostsResponse {
	items := make([]*infrav1.Host, len(rows))
	for i, h := range rows {
		items[i] = &infrav1.Host{
			Host:         h.Host,
			Subsystem:    h.Subsystem,
			Cpu:          h.CPU,
			Mem:          h.Mem,
			Disk:         h.Disk,
			Saturation:   h.Saturation,
			Tone:         h.Tone,
			Zone:         h.Zone,
			Rps:          h.RPS,
			ErrorRate:    h.ErrorRate,
			P99Ms:        h.P99Ms,
			Status:       string(h.Status),
			LastSeenMs:   h.LastSeenMs,
			RequestCount: h.RequestCount,
			ErrorCount:   h.ErrorCount,
		}
	}
	return &infrav1.ListHostsResponse{Items: items}
}

func toProtoHostOverview(resp hostdetail.HostOverview) *infrav1.HostOverview {
	var about *infrav1.HostAbout
	if resp.About != nil {
		about = &infrav1.HostAbout{
			OsType:        resp.About.OSType,
			OsDescription: resp.About.OSDescription,
			Arch:          resp.About.Arch,
			HostId:        resp.About.HostID,
			CloudProvider: resp.About.CloudProvider,
			CloudPlatform: resp.About.CloudPlatform,
			CloudRegion:   resp.About.CloudRegion,
			CloudZone:     resp.About.CloudZone,
			K8SNodeName:   resp.About.K8SNodeName,
		}
	}
	return &infrav1.HostOverview{
		Host:             resp.Host,
		LastSeenMs:       resp.LastSeenMs,
		Environments:     resp.Environments,
		Namespaces:       resp.Namespaces,
		CpuPct:           resp.CPUPct,
		MemoryPct:        resp.MemoryPct,
		DiskPct:          resp.DiskPct,
		Load_1M:          resp.Load1m,
		Load_5M:          resp.Load5m,
		Load_15M:         resp.Load15m,
		ProcessCount:     resp.ProcessCount,
		AvailableMetrics: resp.AvailableMetrics,
		About:            about,
	}
}

func toProtoSeries(rows []seriesgroup.Point) *infrav1.SeriesResponse {
	items := make([]*infrav1.SeriesPoint, len(rows))
	for i, p := range rows {
		items[i] = &infrav1.SeriesPoint{
			TimeBucketMs: p.TimeBucket.UnixMilli(),
			Series:       p.Series,
			Value:        p.Value,
		}
	}
	return &infrav1.SeriesResponse{Items: items}
}

func toProtoFleetPods(rows []fleet.FleetPod) *infrav1.ListFleetPodsResponse {
	items := make([]*infrav1.FleetPod, len(rows))
	for i, p := range rows {
		items[i] = &infrav1.FleetPod{
			Pod:          p.Pod,
			Host:         p.Host,
			Services:     p.Services,
			RequestCount: p.RequestCount,
			ErrorCount:   p.ErrorCount,
			ErrorRate:    p.ErrorRate,
			AvgMs:        p.AvgMs,
			P95Ms:        p.P95Ms,
			LastSeenMs:   p.LastSeenMs,
		}
	}
	return &infrav1.ListFleetPodsResponse{Items: items}
}

func toProtoPodOverview(resp containerdetail.PodOverview) *infrav1.PodOverview {
	return &infrav1.PodOverview{
		Pod:              resp.Pod,
		Host:             resp.Host,
		LastSeenMs:       resp.LastSeenMs,
		Containers:       resp.Containers,
		Services:         resp.Services,
		Environments:     resp.Environments,
		Namespaces:       resp.Namespaces,
		RequestCount:     resp.RequestCount,
		ErrorCount:       resp.ErrorCount,
		ErrorRate:        resp.ErrorRate,
		AvgMs:            resp.AvgMs,
		P95Ms:            resp.P95Ms,
		AvailableMetrics: resp.AvailableMetrics,
	}
}

func toProtoNodes(rows []nodes.InfrastructureNode) *infrav1.ListNodesResponse {
	items := make([]*infrav1.InfraNode, len(rows))
	for i, n := range rows {
		items[i] = &infrav1.InfraNode{
			Host:         n.Host,
			PodCount:     n.PodCount,
			Services:     n.Services,
			RequestCount: n.RequestCount,
			ErrorCount:   n.ErrorCount,
			ErrorRate:    n.ErrorRate,
			AvgMs:        n.AvgMs,
			P95Ms:        n.P95Ms,
			LastSeenMs:   n.LastSeenMs,
		}
	}
	return &infrav1.ListNodesResponse{Items: items}
}

func toProtoNodeServices(rows []nodes.InfrastructureNodeService) *infrav1.InfraNodeServicesResponse {
	items := make([]*infrav1.InfraNodeService, len(rows))
	for i, s := range rows {
		items[i] = &infrav1.InfraNodeService{
			Service:      s.ServiceName,
			RequestCount: s.RequestCount,
			ErrorCount:   s.ErrorCount,
			ErrorRate:    s.ErrorRate,
			AvgMs:        s.AvgMs,
			P95Ms:        s.P95Ms,
			PodCount:     s.PodCount,
		}
	}
	return &infrav1.InfraNodeServicesResponse{Items: items}
}
