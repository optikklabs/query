package infraconsts

// Error-rate percentages above which a host is degraded or unhealthy.
const (
	DegradedErrorPct  = 2.0
	UnhealthyErrorPct = 10.0
)

// RatioPct converts an OpenTelemetry utilization ratio (0..1) to a percentage.
func RatioPct(ratio float64) float64 {
	return ratio * PercentageMultiplier
}

// Mean returns the mean of values, or nil when there are none.
func Mean(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return new(sum / float64(len(values)))
}

// UsageFilterSQL keeps only idle CPU and used memory from per-state utilization series.
const UsageFilterSQL = `NOT (metric_name = '` + MetricSystemCPUUtilization + `' AND attributes['state'] != 'idle')
		  AND NOT (metric_name = '` + MetricSystemMemoryUtilization + `' AND attributes['state'] != 'used')`

// UtilizationContractColsSQL selects row/valid counts and the mean utilization ratio
// without falling back to non-idle CPU or non-used memory states.
const UtilizationContractColsSQL = `count() AS total_rows,
		       sumIf(val_count, ` + UsageFilterSQL + `) AS valid_count,
		       if(metric_name = '` + MetricSystemCPUUtilization + `',
		          1 - sumIf(val_sum, attributes['state'] = 'idle') / nullIf(sumIf(val_count, attributes['state'] = 'idle'), 0),
		          if(metric_name = '` + MetricSystemMemoryUtilization + `',
		             sumIf(val_sum, attributes['state'] = 'used') / nullIf(sumIf(val_count, attributes['state'] = 'used'), 0),
		             sum(val_sum) / nullIf(sum(val_count), 0))) AS value`

// MissingUtilizationStateMsg returns the validation message for a utilization
// metric missing its required OTel state attribute.
func MissingUtilizationStateMsg(metricName string) string {
	switch metricName {
	case MetricSystemCPUUtilization:
		return "system.cpu.utilization is missing required attribute state='idle'"
	case MetricSystemMemoryUtilization:
		return "system.memory.utilization is missing required attribute state='used'"
	default:
		return metricName + " has no valid samples (val_count is 0)"
	}
}

// InvalidUtilizationMsg returns an error message if a grouped utilization row
// exists without any valid state samples, or "" when valid.
func InvalidUtilizationMsg(metricName string, totalRows, validCount uint64, val *float64) string {
	if totalRows > 0 && (validCount == 0 || val == nil) {
		return MissingUtilizationStateMsg(metricName)
	}
	return ""
}
