package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/optikklabs/query/internal/infra/metrics"
	types "github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
	"github.com/optikklabs/query/internal/shared/httputil"
)

const (
	maxTenantLimiterEntries = 10_000
	tenantLimiterTTL        = 15 * time.Minute
)

// TenantLimiter enforces a shared per-tenant token bucket across HTTP and gRPC.
type TenantLimiter struct {
	rl *keyedLimiter[int64]
}

func NewTenantLimiter(reqsPerSec float64, burst int) *TenantLimiter {
	return &TenantLimiter{
		rl: newKeyedLimiter[int64](reqsPerSec, burst, maxTenantLimiterEntries, tenantLimiterTTL),
	}
}

func (l *TenantLimiter) Allow(tenantID int64) bool {
	if tenantID == 0 {
		return true
	}
	return l.rl.allow(tenantID)
}

func (l *TenantLimiter) HTTPMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := types.TenantFrom(r.Context()).TenantID
			if !l.Allow(tenantID) {
				metrics.APIRateLimitedTotal.WithLabelValues(strconv.FormatInt(tenantID, 10)).Inc()
				httputil.RespondErrorWithCause(w, r, http.StatusTooManyRequests, errorcode.RateLimited, "Too many requests", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TenantRateLimit(reqsPerSec float64, burst int) func(http.Handler) http.Handler {
	return NewTenantLimiter(reqsPerSec, burst).HTTPMiddleware()
}
