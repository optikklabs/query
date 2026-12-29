package grpcutil

import "time"

const (
	StreamMaxLifetime             = 30 * time.Minute
	StreamHeartbeatInterval       = 15 * time.Second
	DefaultPollInterval           = 2 * time.Second
	MinPollInterval               = time.Second
	MaxPollInterval               = 10 * time.Second
	SeenRetentionMs         int64 = 120_000
)

func ClampPollInterval(d time.Duration) time.Duration {
	if d <= 0 {
		return DefaultPollInterval
	}
	if d < MinPollInterval {
		return MinPollInterval
	}
	if d > MaxPollInterval {
		return MaxPollInterval
	}
	return d
}

func PruneSeen[K comparable](seen map[K]int64, cutoffMs int64) {
	for id, ts := range seen {
		if ts < cutoffMs {
			delete(seen, id)
		}
	}
}
