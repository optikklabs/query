package shared

import (
	"github.com/optikklabs/query/internal/modules/infrastructure/shared/seriesgroup"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/infraconsts"
)

const UnknownHost = "unknown"

var ErrUnknownMetricGroup = errorcode.ValidationError{Msg: "unknown metric group"}

func ScaleSeries(rows []seriesgroup.Point, def seriesgroup.Def) []seriesgroup.Point {
	if rows == nil {
		return []seriesgroup.Point{}
	}
	for i := range rows {
		rows[i].Value *= def.Scale
	}
	return rows
}

func FoldCPU(m map[string]float64) *float64 {
	return AveragePresent(m,
		infraconsts.MetricSystemCPUUtilization,
		infraconsts.MetricSystemCPUUsage,
		infraconsts.MetricProcessCPUUsage,
	)
}

func FoldMem(m map[string]float64) *float64 {
	var values []float64
	if v, ok := m[infraconsts.MetricSystemMemoryUtilization]; ok {
		values = append(values, infraconsts.RatioPct(v))
	}
	if heapMax := m[infraconsts.MetricJVMMemoryMax]; heapMax > 0 {
		if heapUsed, ok := m[infraconsts.MetricJVMMemoryUsed]; ok {
			values = append(values, infraconsts.RatioPct(heapUsed/heapMax))
		}
	}
	return infraconsts.Mean(values)
}

func AveragePresent(m map[string]float64, metricNames ...string) *float64 {
	var values []float64
	for _, name := range metricNames {
		if v, ok := m[name]; ok {
			values = append(values, infraconsts.RatioPct(v))
		}
	}
	return infraconsts.Mean(values)
}
