package contracts

import (
	"reflect"
	"time"
)

type APIResponse struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`

	Comparison  any          `json:"comparison,omitempty"`
	Error       *ErrorDetail `json:"error,omitempty"`
	TimestampMs int64        `json:"timestampMs"`
}

type ErrorDetail struct {
	Code        string `json:"code"`
	Message     string `json:"message"`
	TimestampMs int64  `json:"timestampMs"`
	Path        string `json:"path,omitempty"`
	RequestID   string `json:"requestId,omitempty"`
}

// PageInfo describes cursor-based pagination state for list endpoints.
type PageInfo struct {
	HasMore    bool   `json:"hasMore"`
	NextCursor string `json:"nextCursor,omitempty"`
	Limit      int    `json:"limit"`
}

// DeletedResponse acknowledges deletion of a resource by ID or name.
type DeletedResponse[T comparable] struct {
	Deleted T `json:"deleted"`
}

// ItemsResponse wraps an unpaginated list endpoint.
type ItemsResponse[T any] struct {
	Items []T `json:"items"`
}

type itemsNormalizer interface {
	normalizeItems() any
}

func (r ItemsResponse[T]) normalizeItems() any {
	if r.Items == nil {
		return ItemsResponse[T]{Items: make([]T, 0)}
	}
	return r
}

// OKResponse acknowledges a write operation that returns no resource body.
type OKResponse struct {
	OK bool `json:"ok"`
}

func Success(data any) APIResponse {
	return APIResponse{Success: true, Data: emptyIfNilSlice(data), TimestampMs: time.Now().UTC().UnixMilli()}
}

func SuccessWithComparison(data, comparison any) APIResponse {
	return APIResponse{
		Success:     true,
		Data:        emptyIfNilSlice(data),
		Comparison:  emptyIfNilSlice(comparison),
		TimestampMs: time.Now().UTC().UnixMilli(),
	}
}

func Failure(code, msg, path, requestID string) APIResponse {
	now := time.Now().UTC().UnixMilli()
	return APIResponse{
		Success:     false,
		Error:       &ErrorDetail{Code: code, Message: msg, TimestampMs: now, Path: path, RequestID: requestID},
		TimestampMs: now,
	}
}

// emptyIfNilSlice turns a nil slice (or nil ItemsResponse.Items) into an empty
// slice, so list endpoints with no rows encode [] instead of null.
func emptyIfNilSlice(data any) any {
	if n, ok := data.(itemsNormalizer); ok {
		return n.normalizeItems()
	}
	if v := reflect.ValueOf(data); v.Kind() == reflect.Slice && v.IsNil() {
		return reflect.MakeSlice(v.Type(), 0, 0).Interface()
	}
	return data
}
