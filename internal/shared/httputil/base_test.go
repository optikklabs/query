package httputil

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/optikklabs/query/internal/shared/filterutil"
)

func TestClientIPTrustsOnlyTraefikXFFEntry(t *testing.T) {
	router := chi.NewRouter()
	router.Use(middleware.ClientIPFromXFFTrustedProxies(1))
	router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, ClientIP(r))
	})

	for _, tc := range []struct {
		name       string
		xff        string
		remoteAddr string
		want       string
	}{
		{name: "proxy address", xff: "203.0.113.9", remoteAddr: "10.0.0.2:1234", want: "203.0.113.9"},
		{name: "spoofed prefix", xff: "192.0.2.1, 203.0.113.9", remoteAddr: "10.0.0.2:1234", want: "203.0.113.9"},
		{name: "direct fallback", remoteAddr: "198.51.100.4:1234", want: "198.51.100.4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if got := resp.Body.String(); got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseIDParam(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int64
		ok    bool
	}{
		{"42", 42, true}, {"", 0, false}, {"0", 0, false}, {"-1", 0, false},
		{"abc", 0, false}, {"9223372036854775808", 0, false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			route := chi.NewRouteContext()
			route.URLParams.Add("id", tc.value)
			req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, route))
			got, ok := ParseIDParam(httptest.NewRecorder(), req, "id")
			if got != tc.want || ok != tc.ok {
				t.Fatalf("ParseIDParam(%q) = (%d, %v), want (%d, %v)", tc.value, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParseRangeRejectsInvalidWindows(t *testing.T) {
	for _, target := range []string{
		"/",
		"/?startMs=1000",
		"/?endMs=2000",
		"/?start=1000&end=2000",
		"/?startTime=1000&endTime=2000",
		"/?startMs=2000&endMs=1000",
		"/?startMs=1000&endMs=1000",
		"/?startMs=1&endMs=2592000002",
		"/?startMs=abc&endMs=2000",
	} {
		req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
		if _, _, err := parseRange(req, filterutil.MaxTimeRangeMs); err == nil {
			t.Fatalf("parseRange(%q) unexpectedly accepted the window", target)
		}
	}
}

func TestParseRangeAcceptsValidWindow(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?startMs=1000&endMs=2000", http.NoBody)
	start, end, err := parseRange(req, filterutil.MaxTimeRangeMs)
	if err != nil {
		t.Fatalf("parseRange: %v", err)
	}
	if start != 1000 || end != 2000 {
		t.Fatalf("parseRange = (%d, %d), want (1000, 2000)", start, end)
	}
}

func TestBindJSON(t *testing.T) {
	type body struct {
		Name string `json:"name"`
	}
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"valid", `{"name":"a"}`, true},
		{"unknown field", `{"name":"a","extra":1}`, false},
		{"trailing value", `{"name":"a"}{"name":"b"}`, false},
		{"trailing garbage", `{"name":"a"} x`, false},
		{"empty", ``, false},
		{"too large", `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			var v body
			if got := BindJSON(rec, req, &v); got != tc.ok {
				t.Fatalf("BindJSON = %v, want %v", got, tc.ok)
			}
			if !tc.ok && rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestComparisonShift(t *testing.T) {
	const window = int64(3_600_000)
	for _, tc := range []struct {
		preset string
		want   int64
		ok     bool
	}{
		{"previous_period", window, true},
		{"previous_day", 86_400_000, true},
		{"previous_week", 604_800_000, true},
		{"", 0, true},
		{"bogus", 0, false},
	} {
		got, err := comparisonShift(tc.preset, window)
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("comparisonShift(%q) = (%d, %v), want (%d, ok=%v)", tc.preset, got, err, tc.want, tc.ok)
		}
	}
}

func TestMonthRangeCap(t *testing.T) {
	const month = 31 * 86400000
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/?startMs=1&endMs=%d", month+1), http.NoBody)
	if _, _, err := parseRange(req, month); err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseRange(req, filterutil.MaxTimeRangeMs); err == nil {
		t.Fatal("general range cap changed")
	}
}
