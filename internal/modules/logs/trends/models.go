package trends

import "github.com/optikklabs/query/internal/modules/logs/shared"

type TrendsRequest struct {
	shared.RangeRequest
}

type Summary struct {
	Total  uint64 `json:"total"`
	Errors uint64 `json:"errors"`
	Warns  uint64 `json:"warns"`
}

type TrendBucket struct {
	TimeBucketMs int64  `json:"timeBucketMs"`
	Total        uint64 `json:"total"`
	Error        uint64 `json:"error"`
	Warn         uint64 `json:"warn"`
	Info         uint64 `json:"info"`
	Debug        uint64 `json:"debug"`
	Unset        uint64 `json:"unset"`
}
