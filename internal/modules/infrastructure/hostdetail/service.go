package hostdetail

import (
	"context"

	"golang.org/x/sync/errgroup"

	"github.com/optikklabs/query/internal/modules/infrastructure/shared"
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesdefs"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/nullable"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetHostSeries(ctx context.Context, tenantID int64, host, metricID string, startMs, endMs int64) ([]SeriesPoint, error) {
	def, ok := seriesdefs.Host.Def(metricID)
	if !ok {
		return nil, shared.ErrUnknownMetricGroup
	}
	rows, err := s.repo.QueryHostSeries(ctx, tenantID, host, startMs, endMs, def)
	if err != nil {
		return nil, err
	}
	return shared.ScaleSeries(rows, def), nil
}

func (s *Service) GetHostOverview(ctx context.Context, tenantID int64, host string, startMs, endMs int64) (HostOverview, error) {
	var (
		meta HostMetaRow
		kpis []KPIRow
	)
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		var err error
		meta, err = s.repo.QueryHostMeta(groupCtx, tenantID, host, startMs, endMs)
		return err
	})
	group.Go(func() error {
		var err error
		kpis, err = s.repo.QueryKPIs(groupCtx, tenantID, host, startMs, endMs)
		return err
	})
	if err := group.Wait(); err != nil {
		return HostOverview{}, err
	}

	out := HostOverview{
		Host:             host,
		LastSeenMs:       nullable.TimePtrMs(meta.LastSeen),
		Environments:     nullable.OrEmpty(meta.Environments),
		Namespaces:       nullable.OrEmpty(meta.Namespaces),
		AvailableMetrics: nullable.OrEmpty(seriesdefs.Host.GroupsFor(meta.MetricNames)),
		About:            aboutFromMeta(meta),
	}
	if err := foldKPIs(kpis, &out); err != nil {
		return HostOverview{}, err
	}
	return out, nil
}

func aboutFromMeta(meta HostMetaRow) *HostAbout {
	about := HostAbout{
		OSType:        meta.OSType,
		OSDescription: meta.OSDescription,
		Arch:          meta.HostArch,
		HostID:        meta.HostID,
		CloudProvider: meta.CloudProvider,
		CloudPlatform: meta.CloudPlatform,
		CloudRegion:   meta.CloudRegion,
		CloudZone:     meta.CloudZone,
		K8SNodeName:   meta.K8SNodeName,
	}
	if about == (HostAbout{}) {
		return nil
	}
	return &about
}

func foldKPIs(rows []KPIRow, out *HostOverview) error {
	var hasCPU, hasMem bool
	var cpuIdle, memUsed *float64
	for _, row := range rows {
		v := row.Value
		switch row.MetricName {
		case infraconsts.MetricSystemCPUUtilization:
			hasCPU = true
			if row.State == "idle" {
				cpuIdle = new(v)
			}
		case infraconsts.MetricSystemMemoryUtilization:
			hasMem = true
			if row.State == "used" {
				memUsed = new(infraconsts.RatioPct(v))
			}
		case infraconsts.MetricSystemFilesystemUtil:
			if pct := infraconsts.RatioPct(v); out.DiskPct == nil || pct > *out.DiskPct {
				out.DiskPct = new(pct)
			}
		case infraconsts.MetricSystemCPULoadAvg1m:
			out.Load1m = new(v)
		case infraconsts.MetricSystemCPULoadAvg5m:
			out.Load5m = new(v)
		case infraconsts.MetricSystemCPULoadAvg15m:
			out.Load15m = new(v)
		case infraconsts.MetricSystemProcessCount:
			out.ProcessCount = new(v)
		}
	}
	if hasCPU && cpuIdle == nil {
		return errorcode.ValidationError{Msg: infraconsts.MissingUtilizationStateMsg(infraconsts.MetricSystemCPUUtilization)}
	}
	if hasMem && memUsed == nil {
		return errorcode.ValidationError{Msg: infraconsts.MissingUtilizationStateMsg(infraconsts.MetricSystemMemoryUtilization)}
	}
	if cpuIdle != nil {
		out.CPUPct = new(infraconsts.RatioPct(1 - *cpuIdle))
	}
	out.MemoryPct = memUsed
	return nil
}
