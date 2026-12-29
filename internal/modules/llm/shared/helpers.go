package shared

import (
	"fmt"
	"math"
)

const RollupTable = "optikk.llm_stats_1m"

func WrapLLMError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("llm %s: %w", operation, err)
}

func FinitePtr(p *float64) *float64 {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return nil
	}
	return p
}
