package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	_ "net/http/pprof"
	"sync/atomic"
	"time"

	"github.com/sony/gobreaker/v2"
	"golang.org/x/time/rate"

	"example.com/goeng/internal/version"
)

type App struct {
	env     string
	log     *slog.Logger
	started time.Time
	reqs    atomic.Uint64
	traces  atomic.Uint64
	limiter *rate.Limiter
	breaker *gobreaker.CircuitBreaker[any]
}

func New(env string, log *slog.Logger) *App {
	return &App{
		env:     env,
		log:     log,
		started: time.Now(),
		limiter: rate.NewLimiter(rate.Limit(20), 40),
		breaker: gobreaker.NewCircuitBreaker[any](gobreaker.Settings{
			Name:        "handler",
			MaxRequests: 1,
			Interval:    10 * time.Second,
			Timeout:     5 * time.Second,
			ReadyToTrip: func(c gobreaker.Counts) bool {
				return c.ConsecutiveFailures >= 3
			},
		}),
	}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "env": a.env})
	})
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{
			"version":  version.Version,
			"commit":   version.Commit,
			"built_at": version.BuiltAt,
		})
	})
	mux.HandleFunc("GET /hello/{name}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		defer cancel()
		select {
		case <-ctx.Done():
			writeJSON(w, 504, map[string]string{"error": "timeout"})
		default:
			writeJSON(w, 200, map[string]string{"message": "hello " + r.PathValue("name")})
		}
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		uptime := time.Since(a.started).Seconds()
		_, _ = w.Write([]byte("# TYPE http_requests_total counter\n"))
		_, _ = w.Write([]byte("http_requests_total " + itoa(a.reqs.Load()) + "\n"))
		_, _ = w.Write([]byte("# TYPE app_uptime_seconds gauge\n"))
		_, _ = w.Write([]byte("app_uptime_seconds " + ftoa(uptime) + "\n"))
	})
	mux.Handle("/debug/pprof/", http.DefaultServeMux)
	return a.middleware(mux)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (a *App) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		traceID := "trace-" + itoa(a.traces.Add(1))
		w.Header().Set("X-Trace-ID", traceID)
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				if sw.status == 0 {
					writeJSON(sw, http.StatusInternalServerError, map[string]string{"error": "internal"})
				}
				a.log.Error("panic", "trace_id", traceID, "panic", rec)
			}
			a.reqs.Add(1)
			a.log.Info("request", "trace_id", traceID, "method", r.Method, "path", r.URL.Path,
				"status", sw.statusCode(), "ms", time.Since(start).Milliseconds())
		}()

		if !a.limiter.Allow() {
			w.Header().Set("Retry-After", "1")
			writeJSON(sw, http.StatusTooManyRequests, map[string]string{"error": "rate limited"})
			return
		}

		_, err := a.breaker.Execute(func() (any, error) {
			next.ServeHTTP(sw, r)
			if code := sw.statusCode(); code >= 500 {
				return nil, fmt.Errorf("downstream status %d", code)
			}
			return nil, nil
		})
		if err != nil && (errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests)) {
			if sw.status == 0 {
				writeJSON(sw, http.StatusServiceUnavailable, map[string]string{"error": "circuit open"})
			}
		}
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func itoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func ftoa(f float64) string {
	return time.Duration(f * float64(time.Second)).String()
}
