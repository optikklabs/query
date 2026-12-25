package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSMiddleware(t *testing.T) {
	handler := CORSMiddleware("https://app.optikk.in")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name           string
		method         string
		origin         string
		wantStatus     int
		wantACAO       string
		wantCreds      string
		wantVary       string
		wantMaxAge     string
		wantExposeHdrs string
	}{
		{
			name:       "preflight allowed origin",
			method:     http.MethodOptions,
			origin:     "https://app.optikk.in",
			wantStatus: http.StatusNoContent,
			wantACAO:   "https://app.optikk.in",
			wantCreds:  "true",
			wantVary:   "Origin",
			wantMaxAge: "86400",
		},
		{
			name:           "request allowed origin",
			method:         http.MethodGet,
			origin:         "https://app.optikk.in",
			wantStatus:     http.StatusOK,
			wantACAO:       "https://app.optikk.in",
			wantCreds:      "true",
			wantVary:       "Origin",
			wantExposeHdrs: "X-Tenant-Id",
		},
		{
			name:       "preflight disallowed origin",
			method:     http.MethodOptions,
			origin:     "https://evil.example",
			wantStatus: http.StatusNoContent,
			wantMaxAge: "86400",
		},
		{
			name:           "request disallowed origin",
			method:         http.MethodGet,
			origin:         "https://evil.example",
			wantStatus:     http.StatusOK,
			wantExposeHdrs: "X-Tenant-Id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "/api/v1/auth/refresh", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.wantACAO {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tc.wantACAO)
			}
			if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != tc.wantCreds {
				t.Errorf("Access-Control-Allow-Credentials = %q, want %q", got, tc.wantCreds)
			}
			if got := rec.Header().Get("Vary"); got != tc.wantVary {
				t.Errorf("Vary = %q, want %q", got, tc.wantVary)
			}
			if got := rec.Header().Get("Access-Control-Max-Age"); got != tc.wantMaxAge {
				t.Errorf("Access-Control-Max-Age = %q, want %q", got, tc.wantMaxAge)
			}
			if got := rec.Header().Get("Access-Control-Expose-Headers"); got != tc.wantExposeHdrs {
				t.Errorf("Access-Control-Expose-Headers = %q, want %q", got, tc.wantExposeHdrs)
			}
		})
	}
}
