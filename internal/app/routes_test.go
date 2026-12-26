package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/optikklabs/query/internal/config"
	"github.com/optikklabs/query/internal/shared/contracts"
	"github.com/optikklabs/query/internal/shared/errorcode"
)

func TestUnmatchedRoutesReturnJSONEnvelope(t *testing.T) {
	a := &App{
		Config: config.Config{},
		Infra:  &Infra{},
	}
	router := a.Router()

	cases := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   string
	}{
		{"root not found", http.MethodGet, "/does-not-exist", http.StatusNotFound, errorcode.NotFound},
		{"api not found", http.MethodGet, "/api/v1/does-not-exist", http.StatusNotFound, errorcode.NotFound},
		{"method not allowed", http.MethodPost, "/health", http.StatusMethodNotAllowed, errorcode.MethodNotAllowed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, http.NoBody)
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var env contracts.APIResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("expected JSON envelope, got %q: %v", rec.Body.String(), err)
			}
			if env.Success || env.Error == nil || env.Error.Code != tc.wantCode {
				t.Fatalf("unexpected envelope: %+v", env)
			}
			if env.Error.Path != tc.path || env.Error.RequestID == "" {
				t.Fatalf("missing path/requestId in error detail: %+v", env.Error)
			}
		})
	}
}
