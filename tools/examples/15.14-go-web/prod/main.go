package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Config struct {
	Addr      string
	DBPath    string
	UploadDir string
}

type User struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	Name       string `gorm:"uniqueIndex" json:"name"`
	PassHash   string `json:"-"`
	OrderCount int    `json:"order_count"`
}

type Order struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	UserID         uint      `json:"user_id"`
	Sku            string    `json:"sku"`
	Amount         int64     `json:"amount"`
	IdempotencyKey string    `gorm:"uniqueIndex" json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
}

type App struct {
	db        *gorm.DB
	uploadDir string
	mu        sync.Mutex
	tokens    map[string]string
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func hashPass(p string) string {
	sum := sha256.Sum256([]byte(p + ":demo-salt"))
	return hex.EncodeToString(sum[:])
}

func newApp(cfg Config) (*App, error) {
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		return nil, err
	}
	db, err := gorm.Open(sqlite.Open(cfg.DBPath), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&User{}, &Order{}); err != nil {
		return nil, err
	}
	if err := db.Where("name = ?", "alice").FirstOrCreate(&User{
		Name: "alice", PassHash: hashPass("secret"),
	}).Error; err != nil {
		return nil, err
	}
	return &App{db: db, uploadDir: cfg.UploadDir, tokens: map[string]string{}}, nil
}

func (a *App) issueToken(user string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	a.tokens[tok] = user
	a.mu.Unlock()
	return tok
}

func (a *App) userFrom(r *http.Request) (uint, bool) {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" || raw == r.Header.Get("Authorization") {
		return 0, false
	}
	a.mu.Lock()
	name, ok := a.tokens[raw]
	a.mu.Unlock()
	if !ok {
		return 0, false
	}
	var u User
	if err := a.db.Where("name = ?", name).First(&u).Error; err != nil {
		return 0, false
	}
	return u.ID, true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.userFrom(r); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	var u User
	if err := a.db.Where("name = ?", in.Username).First(&u).Error; err != nil ||
		u.PassHash != hashPass(in.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bad credentials"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": a.issueToken(u.Name)})
}

func (a *App) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userFrom(r)
	var in struct {
		Sku            string `json:"sku"`
		Amount         int64  `json:"amount"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(in.Sku) == "" || in.Amount <= 0 || in.IdempotencyKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sku, amount > 0 and idempotency_key required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
	defer cancel()
	var out Order
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old Order
		if err := tx.Where("idempotency_key = ?", in.IdempotencyKey).First(&old).Error; err == nil {
			out = old
			return nil
		}
		out = Order{UserID: uid, Sku: in.Sku, Amount: in.Amount, IdempotencyKey: in.IdempotencyKey}
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		return tx.Model(&User{}).Where("id = ?", uid).
			UpdateColumn("order_count", gorm.Expr("order_count + 1")).Error
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "transaction failed"})
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *App) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userFrom(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad id"})
		return
	}
	var o Order
	err = a.db.WithContext(r.Context()).Where("id = ? AND user_id = ?", id, uid).First(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (a *App) handleStats(w http.ResponseWriter, r *http.Request) {
	sqlDB, err := a.db.DB()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db handle"})
		return
	}
	var n int
	if err := sqlDB.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM orders").Scan(&n); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "query failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"orders": n})
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, (1<<20)+4096)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file too large"})
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file field required"})
		return
	}
	defer f.Close()
	tmp, err := os.CreateTemp(a.uploadDir, "upload-*")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "create file"})
		return
	}
	defer tmp.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, sum), io.LimitReader(f, (1<<20)+1))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "copy failed"})
		return
	}
	if n > 1<<20 {
		os.Remove(tmp.Name())
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file over 1 MiB"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"file": filepath.Base(hdr.Filename), "bytes": n, "sha256": hex.EncodeToString(sum.Sum(nil)),
	})
}

func (a *App) handleSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unsupported", http.StatusInternalServerError)
		return
	}
	for i := 1; i <= 2; i++ {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
		fmt.Fprintf(w, "id: %d\ndata: order-updated-%d\n\n", i, i)
		flusher.Flush()
	}
}

func (a *App) handleWS(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		return
	}
	_ = c.Write(ctx, typ, append([]byte("echo:"), data...))
	c.Close(websocket.StatusNormalClosure, "bye")
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/orders", a.auth(a.handleCreateOrder))
	mux.HandleFunc("GET /api/orders/{id}", a.auth(a.handleGetOrder))
	mux.HandleFunc("GET /api/stats", a.auth(a.handleStats))
	mux.HandleFunc("POST /api/upload", a.auth(a.handleUpload))
	mux.HandleFunc("GET /api/events", a.auth(a.handleSSE))
	mux.HandleFunc("GET /ws", a.auth(a.handleWS))
	mux.Handle("/debug/pprof/", http.DefaultServeMux)
	return a.middleware(mux)
}

var reqCounter atomic.Uint64

func (a *App) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := fmt.Sprintf("req-%d", reqCounter.Add(1))
		w.Header().Set("X-Request-ID", reqID)
		rw := &statusWriter{ResponseWriter: w, status: 200}
		defer func() {
			if rec := recover(); rec != nil {
				writeJSON(rw, http.StatusInternalServerError, map[string]string{"error": "panic recovered"})
			}
			slog.Info("request", "id", reqID, "method", r.Method, "path", r.URL.Path,
				"status", rw.status, "ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack unsupported")
	}
	return h.Hijack()
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func main() {
	cfg := Config{
		Addr:      env("APP_ADDR", "127.0.0.1:18087"),
		DBPath:    env("APP_DB", filepath.Join(os.TempDir(), "go-web-demo.db")),
		UploadDir: env("APP_UPLOAD_DIR", filepath.Join(os.TempDir(), "go-web-uploads")),
	}
	a, err := newApp(cfg)
	if err != nil {
		slog.Error("init failed", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{Addr: cfg.Addr, Handler: a.routes(), ReadHeaderTimeout: 2 * time.Second}
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown failed", "err", err)
	}
	slog.Info("shutdown complete")
}
