package app

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/time/rate"
)

func TestRoutes(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := New("test", log).Handler()
	for _, tc := range []struct{ path, want string }{
		{"/healthz", `"status":"ok"`},
		{"/version", `"version":"0.1.0"`},
		{"/hello/go", `"message":"hello go"`},
		{"/metrics", `http_requests_total`},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s = %d %s", tc.path, rec.Code, rec.Body.String())
		}
	}
	if !strings.Contains(buf.String(), `"msg":"request"`) || !strings.Contains(buf.String(), `"status":200`) {
		t.Fatalf("no structured status log: %s", buf.String())
	}
}

func TestRecoveryAndStatusLog(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	h := New("test", log).middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(buf.String(), `"msg":"panic"`) || !strings.Contains(buf.String(), `"status":500`) {
		t.Fatalf("missing panic/status log: %s", buf.String())
	}
}

func TestRateLimit(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	a := New("test", log)
	a.limiter = rate.NewLimiter(0, 1)
	h := a.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("first request code = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "rate limited") {
		t.Fatalf("second request = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("missing Retry-After: %v", rec.Header())
	}
}

func TestCircuitBreaker(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	a := New("test", log)
	h := a.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("upstream down")
	}))

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/fail", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("request %d code = %d", i+1, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/fail", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "circuit open") {
		t.Fatalf("open circuit = %d %s", rec.Code, rec.Body.String())
	}
}
