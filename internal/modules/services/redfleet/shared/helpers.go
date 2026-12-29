package shared

import (
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/spanstats"
)

func WindowSeconds(f Filters) (float64, error) {
	if f.EndMs <= f.StartMs {
		return 0, errorcode.ValidationError{Msg: "time window must be positive"}
	}
	return float64(f.EndMs-f.StartMs) / 1000.0, nil
}

func FinitePtr(v float64, label string) (*float64, error) {
	f, err := spanstats.FiniteFloat(v, label)
	if err != nil {
		return nil, err
	}
	return &f, nil
}
