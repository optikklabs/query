package ingestion

import (
	"context"
	"net/http"
	"time"

	"github.com/optikklabs/query/internal/modules/ingestion/core"
	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *core.Service
}

func NewHandler(svc *core.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	httputil.HandleBoundedRange(w, r, (31 * 24 * time.Hour).Milliseconds(), "Failed to query ingestion overview", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svc.Overview(ctx, tenantID, startMs, endMs)
	})
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	httputil.HandleBoundedRange(w, r, (48 * time.Hour).Milliseconds(), "Failed to verify telemetry", func(ctx context.Context, tenant, start, end int64) (any, error) {
		return h.svc.Verify(ctx, tenant, start, end)
	})
}
