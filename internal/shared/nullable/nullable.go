// Package nullable converts database NULL-aware values into optional fields.
package nullable

import "time"

// Ptr returns &v when valid and nil otherwise.
func Ptr[T any](v T, valid bool) *T {
	if !valid {
		return nil
	}
	return &v
}

// UnixMsPtr returns t's Unix epoch milliseconds when valid and nil otherwise.
func UnixMsPtr(t time.Time, valid bool) *int64 {
	if !valid {
		return nil
	}
	ms := t.UnixMilli()
	return &ms
}

// TimePtrMs converts a *time.Time into Unix epoch milliseconds.
func TimePtrMs(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	ms := t.UnixMilli()
	return &ms
}

// OrEmpty returns s, or an empty slice when s is nil, so it encodes as []
// rather than null.
func OrEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
