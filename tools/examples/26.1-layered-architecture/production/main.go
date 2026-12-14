// 生产版：真实 Go net/http 服务 + 九段中间件链。只用标准库，不需要 Gin / Echo。
// 跑法：CHAIN=good RATE_LIMIT=5 go run . -addr :18061
//
//	CHAIN=legacy RATE_LIMIT=20 go run . -addr :18062   （复现错序）
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// ---------- 领域层：规则与协议、存储完全无关 ----------
func payable(amount int64, level int) int64 {
	switch level {
	case 3:
		return amount * 85 / 100
	case 2:
		return amount * 92 / 100
	default:
		return amount
	}
}

type createReq struct {
	UserID string `json:"user_id"`
	Amount int64  `json:"amount"`
	Level  int    `json:"level"`
}

type orderRow struct {
	ID      string `json:"id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
	Payable int64  `json:"payable"`
	Status  string `json:"status"`
}

type apiResp struct {
	orderRow
	Error string `json:"error,omitempty"`
}

// ---------- 基础设施层：内存 map 代替数据库 ----------
type orderDAO struct {
	mu   sync.Mutex
	rows map[string]orderRow
}

func newOrderDAO() *orderDAO { return &orderDAO{rows: map[string]orderRow{}} }

func (d *orderDAO) Insert(r orderRow) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.rows[r.ID]; ok {
		return fmt.Errorf("订单 %s 已存在", r.ID)
	}
	d.rows[r.ID] = r
	return nil
}

func (d *orderDAO) Count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.rows)
}

// ---------- 应用层：编排用例，不管 HTTP 与存储细节 ----------
type orderApp struct {
	dao     *orderDAO
	mu      sync.Mutex
	seq     int
	created int
}

func (a *orderApp) Create(req createReq) (orderRow, error) {
	if req.Amount <= 0 {
		return orderRow{}, errors.New("amount must be > 0")
	}
	if req.UserID == "" {
		return orderRow{}, errors.New("user_id is required")
	}
	if req.Level < 1 || req.Level > 3 {
		return orderRow{}, errors.New("level must be 1..3")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seq++
	r := orderRow{
		ID:      fmt.Sprintf("O%d", a.seq),
		UserID:  req.UserID,
		Amount:  req.Amount,
		Payable: payable(req.Amount, req.Level),
		Status:  "CREATED",
	}
	if err := a.dao.Insert(r); err != nil {
		return orderRow{}, err
	}
	a.created++
	return r, nil
}

// ---------- 进程内状态：幂等键、限流令牌、计数器 ----------
type state struct {
	mu       sync.Mutex
	seen     map[string]bool
	counters map[string]int
	tokens   int
	limit    int
	trace    int
	window   time.Time
}

func newState(limit int) *state {
	return &state{
		seen:     map[string]bool{},
		counters: map[string]int{},
		tokens:   limit,
		limit:    limit,
		window:   time.Now(),
	}
}

func (s *state) inc(name string) {
	s.mu.Lock()
	s.counters[name]++
	s.mu.Unlock()
}

func (s *state) snapshot() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for k, v := range s.counters {
		out[k] = v
	}
	out["orders_created"] = s.counters["orders_created"]
	out["tokens_left"] = s.tokens
	return out
}

func (s *state) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.window) >= time.Minute {
		s.window = time.Now()
		s.tokens = s.limit
	}
	if s.tokens <= 0 {
		return false
	}
	s.tokens--
	return true
}

func (s *state) remember(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[key] {
		return false
	}
	s.seen[key] = true
	return true
}

func (s *state) nextTrace() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trace++
	return fmt.Sprintf("trace-%03d", s.trace)
}

// ---------- HTTP 工具 ----------
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// ---------- 九段中间件：外 → 内顺序由 chainGood / chainLegacy 决定 ----------
func recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("recovery: panic=%v", v)
				writeJSON(w, http.StatusInternalServerError, apiResp{Error: "internal error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func metrics(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w}
		// 必须用 defer：panic 会越过 next 之后的代码，后置计数会漏掉 500。
		defer func() {
			s.inc("requests")
		}()
		next.ServeHTTP(sw, r)
	})
}

func i18n(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := r.Header.Get("Accept-Language")
		if lang == "" {
			lang = "zh-CN"
		}
		w.Header().Set("X-Lang", lang)
		next.ServeHTTP(w, r)
	})
}

func idempotent(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !s.remember(key) {
			s.inc("idempotent_dup")
			w.Header().Set("X-Err-Code", "IDEMPOTENT_DUP")
			writeJSON(w, http.StatusConflict, apiResp{Error: "duplicate idempotency key"})
			return
		}
		s.inc("idempotent_new")
		next.ServeHTTP(w, r)
	})
}

func ratelimit(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allow() {
			s.inc("ratelimited")
			w.Header().Set("X-Err-Code", "RATE_LIMITED")
			writeJSON(w, http.StatusTooManyRequests, apiResp{Error: "rate limited"})
			return
		}
		s.inc("ratelimit_pass")
		next.ServeHTTP(w, r)
	})
}

func tracing(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Trace-Id", s.nextTrace())
		next.ServeHTTP(w, r)
	})
}

func authz(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-token" {
			s.inc("authz_denied")
			w.Header().Set("X-Err-Code", "UNAUTHORIZED")
			writeJSON(w, http.StatusUnauthorized, apiResp{Error: "unauthorized"})
			return
		}
		s.inc("authz_pass")
		next.ServeHTTP(w, r)
	})
}

func validate(next http.Handler, s *state) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.inc("validate_calls")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.Header().Set("X-Err-Code", "BAD_BODY")
			writeJSON(w, http.StatusBadRequest, apiResp{Error: "bad body"})
			return
		}
		var req createReq
		if err := json.Unmarshal(body, &req); err != nil || req.UserID == "" || req.Amount <= 0 || req.Level < 1 || req.Level > 3 {
			w.Header().Set("X-Err-Code", "INVALID_PARAM")
			writeJSON(w, http.StatusBadRequest, apiResp{Error: "invalid parameter"})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body)) // 还给业务处理器再读一次
		next.ServeHTTP(w, r)
	})
}

// 正确顺序里的日志：最内层，能拿到最终状态码和业务错误码。
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		log.Printf("logging: path=%s status=%d elapsed_ms=%d errcode=%s",
			r.URL.Path, sw.status, time.Since(start).Milliseconds(), sw.Header().Get("X-Err-Code"))
	})
}

// 错序复现：日志放最外层，且在调用内层之前就写，拿不到状态与错误码。
func loggingNaive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("logging: path=%s", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func chainGood(handler http.Handler, s *state) http.Handler {
	h := handler
	h = logging(h)
	h = validate(h, s)
	h = authz(h, s)
	h = tracing(h, s)
	h = ratelimit(h, s)
	h = idempotent(h, s)
	h = i18n(h)
	h = metrics(h, s)
	h = recovery(h)
	return h
}

// 可退开关：把 validate 放到 authz 前，并把日志挪到最外层。
func chainLegacy(handler http.Handler, s *state) http.Handler {
	h := handler
	h = authz(h, s)
	h = validate(h, s)
	h = tracing(h, s)
	h = ratelimit(h, s)
	h = idempotent(h, s)
	h = i18n(h)
	h = metrics(h, s)
	h = loggingNaive(h)
	return h
}

func main() {
	addr := flag.String("addr", ":18061", "监听地址")
	limit := flag.Int("limit", 0, "每分钟令牌数；0 表示读 RATE_LIMIT 环境变量")
	flag.Parse()
	if *limit <= 0 {
		n, err := strconv.Atoi(os.Getenv("RATE_LIMIT"))
		if err != nil || n <= 0 {
			n = 20
		}
		*limit = n
	}
	chain := os.Getenv("CHAIN")
	if chain == "" {
		chain = "good"
	}

	app := &orderApp{dao: newOrderDAO()}
	st := newState(*limit)
	// 调试入口不进业务链：否则读计数器本身也会消耗令牌、污染计数。
	debugHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.snapshot())
	})
	orderHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("panic") == "1" {
			panic("demo panic from /orders")
		}
		var req createReq
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiResp{Error: "bad body"})
			return
		}
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResp{Error: "bad body"})
			return
		}
		row, err := app.Create(req) // 表现层只调应用层，不知道 map 与 SQL 长什么样
		if err != nil {
			w.Header().Set("X-Err-Code", "CREATE_FAILED")
			writeJSON(w, http.StatusBadRequest, apiResp{Error: err.Error()})
			return
		}
		st.inc("orders_created")
		writeJSON(w, http.StatusOK, apiResp{orderRow: row})
	})

	var orderChain http.Handler
	if chain == "legacy" {
		orderChain = chainLegacy(orderHandler, st)
	} else {
		orderChain = chainGood(orderHandler, st)
	}
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debug/counters" {
			debugHandler.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/orders" {
			http.NotFound(w, r)
			return
		}
		orderChain.ServeHTTP(w, r)
	})
	log.Printf("server: addr=%s chain=%s rate_limit=%d", *addr, chain, *limit)
	log.Fatal(http.ListenAndServe(*addr, root))
}
