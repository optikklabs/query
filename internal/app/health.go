package app

import (
	"net/http"

	"github.com/optikklabs/query/internal/shared/httputil"
)

// health answers liveness and readiness probes. Dependencies are dialled
// during startup, so a serving process is ready by construction.
func (a *App) health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSONContext(r.Context(), w, http.StatusOK, map[string]string{"status": "ok"})
}
