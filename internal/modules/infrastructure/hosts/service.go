package hosts

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/optikklabs/query/internal/modules/infrastructure/shared"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
	"github.com/optikklabs/query/internal/shared/metrics"
	"github.com/optikklabs/query/internal/shared/nullable"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) GetHosts(ctx context.Context, tenantID, startMs, endMs int64, serviceName string) ([]Host, error) {
	util, err := s.repo.QueryHostUtilization(ctx, tenantID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	byHost, order := foldUtilization(util)

	if serviceName == "" {
		out := make([]Host, 0, len(order))
		for _, host := range order {
			out = append(out, byHost[host])
		}
		slices.SortStableFunc(out, func(a, b Host) int { return cmp.Compare(saturationKey(b), saturationKey(a)) })
		return out, nil
	}

	spans, err := s.repo.QueryHostSpans(ctx, tenantID, startMs, endMs, serviceName)
	if err != nil {
		return nil, err
	}
	return enrichWithSpans(byHost, spans, endMs-startMs)
}

func foldUtilization(rows []HostMetricRow) (map[string]Host, []string) {
	byMetric := map[string]map[string]float64{}
	order := []string{}
	for _, r := range rows {
		if _, ok := byMetric[r.Host]; !ok {
			byMetric[r.Host] = map[string]float64{}
			order = append(order, r.Host)
		}
		byMetric[r.Host][r.MetricName] = *r.Value
	}

	byHost := make(map[string]Host, len(order))
	for _, host := range order {
		m := byMetric[host]
		cpu, mem := shared.FoldCPU(m), shared.FoldMem(m)
		disk := shared.AveragePresent(m, infraconsts.MetricSystemDiskUtilization)
		sat := highest(cpu, mem, disk)
		byHost[host] = Host{
			Host:       host,
			Subsystem:  subsystemForHost(host),
			CPU:        cpu,
			Mem:        mem,
			Disk:       disk,
			Saturation: sat,
			Tone:       toneForSaturation(sat),
		}
	}
	return byHost, order
}

func enrichWithSpans(byHost map[string]Host, spans []HostSpansRow, windowMs int64) ([]Host, error) {
	if windowMs <= 0 {
		return nil, errorcode.ValidationError{Msg: "time window must be positive"}
	}
	durationSec := float64(windowMs) / 1000.0
	out := make([]Host, 0, len(spans))
	for _, row := range spans {
		h := byHost[row.Host]
		h.Host = row.Host

		total := int64(row.RequestCount)
		errs := int64(row.ErrorCount)
		errRate := metrics.Percentage(errs, total)
		rps := float64(total) / durationSec

		h.Zone = row.Zone
		h.RPS = &rps
		h.ErrorRate = errRate
		if total > 0 {
			p99, err := spanstats.FiniteFloat(row.P99Ms, "infrastructure.hosts.p99Ms")
			if err != nil {
				return nil, err
			}
			h.P99Ms = &p99
		}
		h.Status = classifyHost(errRate, h.P99Ms)
		h.LastSeenMs = nullable.UnixMsPtr(row.LastSeen, true)
		h.RequestCount = total
		h.ErrorCount = errs
		out = append(out, h)
	}
	return out, nil
}

func classifyHost(errRate, p99Ms *float64) HostStatus {
	er := 0.0
	if errRate != nil {
		er = *errRate
	}
	p99 := 0.0
	if p99Ms != nil {
		p99 = *p99Ms
	}
	switch {
	case er > infraconsts.UnhealthyErrorPct || p99 >= 2000:
		return HostError
	case er > infraconsts.DegradedErrorPct || p99 >= 1000:
		return HostWarn
	default:
		return HostHealthy
	}
}

func subsystemForHost(host string) string {
	h := strings.ToLower(host)
	switch {
	case strings.HasPrefix(h, "kafka") || strings.Contains(h, "broker"):
		return SubsystemKafka
	case strings.HasPrefix(h, "pg") || strings.HasPrefix(h, "postgres") || strings.HasPrefix(h, "mysql") || strings.HasPrefix(h, "db"):
		return SubsystemDatabase
	default:
		return SubsystemOther
	}
}

func toneForSaturation(pct *float64) string {
	switch {
	case pct == nil:
		return "neutral"
	case *pct >= 90:
		return "err"
	case *pct >= 70:
		return "warn"
	default:
		return "ok"
	}
}

func highest(values ...*float64) *float64 {
	var out *float64
	for _, v := range values {
		if v != nil && (out == nil || *v > *out) {
			out = v
		}
	}
	return out
}

func saturationKey(h Host) float64 {
	if h.Saturation == nil {
		return -1
	}
	return *h.Saturation
}
