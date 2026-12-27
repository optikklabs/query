package metricquery

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

func NormalizeType(t string) string {
	normalized := strings.ToLower(t)
	switch normalized {
	case "gauge", "histogram", "summary":
		return normalized
	case "sum":
		return "counter"
	case "exponentialhistogram":
		return "exponential_histogram"
	default:
		return ""
	}
}

func computeValue(row Row, agg string, bucketSec float64, cumulative, histogram bool) (float64, error) {
	if histogram {
		switch agg {
		case "p50", "p95", "p99":
			return quantileFor(row.Quantiles, agg)
		case "sum":
			return row.HistSum, nil
		case "count":
			return float64(row.HistCount), nil
		case "rate":
			return float64(row.HistCount) / bucketSec, nil

		case "avg":
			if row.HistCount == 0 {
				return math.NaN(), nil
			}
			return row.HistSum / float64(row.HistCount), nil
		default:
			return 0, fmt.Errorf("unsupported histogram aggregation %q", agg)
		}
	}
	if cumulative {
		return cumulativeValue(row, agg, bucketSec)
	}
	switch agg {
	case "sum":
		return row.Sum, nil
	case "min":
		return row.Min, nil
	case "max":
		return row.Max, nil
	case "count":
		return float64(row.Count), nil
	case "rate":
		return row.Sum / bucketSec, nil
	case "avg":
		if row.Count == 0 {
			return 0, errors.New("cannot compute average with zero count")
		}
		return row.Sum / float64(row.Count), nil
	default:
		return 0, fmt.Errorf("unsupported aggregation %q", agg)
	}
}

func cumulativeValue(row Row, agg string, bucketSec float64) (float64, error) {
	switch agg {
	case "rate":
		return row.Sum / bucketSec, nil
	case "sum":
		return row.Sum, nil
	default:
		return 0, fmt.Errorf("unsupported cumulative aggregation %q", agg)
	}
}

func quantileFor(qs []float64, aggregation string) (float64, error) {
	var v float64
	switch {
	case aggregation == "p50" && len(qs) >= 1:
		v = qs[0]
	case aggregation == "p95" && len(qs) >= 2:
		v = qs[1]
	case aggregation == "p99" && len(qs) >= 3:
		v = qs[2]
	default:
		return 0, fmt.Errorf("cannot compute %s quantile from histogram data", aggregation)
	}
	return v, nil
}

func ResolveKind(kind Kind) (cumulative, histogram bool, err error) {
	if kind.Variants != 1 {
		return false, false, errors.New("metric name has incompatible series types")
	}

	switch NormalizeType(kind.MetricType) {
	case "summary":
		return false, false, errors.New("summary metrics are not safely aggregatable")
	case "histogram", "exponential_histogram":
		return kind.Temporality == "Cumulative", true, nil
	case "counter":
		return kind.Temporality == "Cumulative" && kind.IsMonotonic, false, nil
	case "gauge":
		return false, false, nil
	default:
		return false, false, fmt.Errorf("unsupported metric type %q", kind.MetricType)
	}
}

func ValidateAggregation(aggregation string, cumulative, histogram bool) error {
	if !histogram && strings.HasPrefix(aggregation, "p") {
		return fmt.Errorf("%s requires a histogram", aggregation)
	}
	if cumulative && !histogram && aggregation != "sum" && aggregation != "rate" {
		return fmt.Errorf("%s is not supported for cumulative counters", aggregation)
	}
	if histogram && (aggregation == "min" || aggregation == "max") {
		return fmt.Errorf("%s is not retained for distribution metrics", aggregation)
	}
	return nil
}

func (k Kind) Resolve(aggregation string) (bool, bool, error) {
	cumulative, hist, err := ResolveKind(k)
	if err == nil {
		err = ValidateAggregation(aggregation, cumulative, hist)
	}
	return cumulative, hist, err
}
