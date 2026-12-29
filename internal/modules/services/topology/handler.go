package topology

import (
	"context"
	"net/http"

	"github.com/optikklabs/query/internal/shared/httputil"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) GetTopology(w http.ResponseWriter, r *http.Request) {
	service := r.URL.Query().Get("service")
	httputil.HandleRangeQuery(w, r, "Failed to build service topology", func(ctx context.Context, tenantID, startMs, endMs int64) (any, error) {
		return h.svc.GetTopology(ctx, tenantID, startMs, endMs, service)
	})
}
