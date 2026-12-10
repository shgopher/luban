// 生产层：一个真的用 client_golang 1.25.0 埋点、真的用 OTel SDK 1.48.0 生成链路的服务。
//
// 两个 HTTP 端口模拟两个服务：:9110 下单、:9111 支付；traceparent 真的走一次网络。
// 三种信号同源：
//   - 指标：Prometheus 抓 /metrics（checkout_duration_seconds 直方图）
//   - 链路：OTel SDK 生成 span 树，存在内存里，/debug/tree 打出来
//   - 日志：slog JSON，trace_id 由 handler 从 context 自动注入
//
// 三个演示开关：-break-propagation 断链、-break-join 日志丢 trace_id、-otel=off 关链路。
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type spanStore struct {
	mu    sync.Mutex
	spans []sdktrace.ReadOnlySpan
}

func (s *spanStore) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spans = append(s.spans, spans...)
	if len(s.spans) > 20000 {
		s.spans = s.spans[len(s.spans)-20000:]
	}
	return nil
}

func (s *spanStore) Shutdown(context.Context) error { return nil }

func (s *spanStore) tree(traceID string) []sdktrace.ReadOnlySpan {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []sdktrace.ReadOnlySpan
	for _, sp := range s.spans {
		if sp.SpanContext().TraceID().String() == traceID {
			out = append(out, sp)
		}
	}
	return out
}

// ctxHandler 从 context 里取当前 span，把 trace_id / span_id 自动写进每条日志。
// 手写 trace_id 一定会漏，这也是后面 -break-join 要演示的坑。
type ctxHandler struct{ slog.Handler }

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanFromContext(ctx).SpanContext(); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h ctxHandler) WithAttrs(as []slog.Attr) slog.Handler { return ctxHandler{h.Handler.WithAttrs(as)} }
func (h ctxHandler) WithGroup(n string) slog.Handler       { return ctxHandler{h.Handler.WithGroup(n)} }

type app struct {
	tracer   trace.Tracer
	store    *spanStore
	log      *slog.Logger
	reqs     *prometheus.CounterVec
	dur      prometheus.Histogram
	n        atomic.Uint64
	slow     atomic.Bool
	lastSlow atomic.Value // string：最近一条慢请求的 trace_id

	slowEvery int
	payURL    string
	client    *http.Client
	otel      bool

	breakPropagation bool
	breakJoin        bool
}

func main() {
	addr := flag.String("addr", ":9110", "下单服务监听地址")
	payAddr := flag.String("pay-addr", ":9111", "支付服务监听地址")
	slowEvery := flag.Int("slow-every", 33, "每 N 个请求注入一个慢请求（33≈3%）")
	otelOn := flag.Bool("otel", true, "是否生成链路（false = 关链路，用于回退）")
	breakProp := flag.Bool("break-propagation", false, "不传 traceparent，复现断链")
	breakJoin := flag.Bool("break-join", false, "慢日志不写 trace_id，复现日志拼不上")
	logPath := flag.String("log", ".cache/logs.jsonl", "日志文件（同时输出到 stdout）")
	flag.Parse()

	if err := os.MkdirAll(".cache", 0o755); err != nil {
		panic(err)
	}
	f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		panic(err)
	}
	base := slog.NewJSONHandler(io.MultiWriter(os.Stdout, f), &slog.HandlerOptions{Level: slog.LevelInfo})

	store := &spanStore{}
	var tp *sdktrace.TracerProvider
	if *otelOn {
		tp = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sdktrace.NewSimpleSpanProcessor(store)))
		otel.SetTracerProvider(tp)
		otel.SetTextMapPropagator(propagation.TraceContext{})
	}

	a := &app{
		tracer:           otel.Tracer("checkout"),
		store:            store,
		log:              slog.New(ctxHandler{base}),
		slowEvery:        *slowEvery,
		payURL:           "http://127.0.0.1" + *payAddr + "/pay",
		client:           &http.Client{Timeout: 5 * time.Second},
		otel:             *otelOn,
		breakPropagation: *breakProp,
		breakJoin:        *breakJoin,
		reqs: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "checkout_requests_total", Help: "下单请求数（按状态码）",
		}, []string{"code"}),
		// 桶边界按「关注 2s 附近的慢请求」来设：1s / 2s / 2.5s / 5s
		dur: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "checkout_duration_seconds",
			Help:    "下单端到端耗时",
			Buckets: []float64{0.05, 0.1, 0.2, 0.5, 1, 2, 2.5, 5},
		}),
	}
	a.lastSlow.Store("")

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/checkout", a.checkout)
	mux.HandleFunc("/debug/tree", a.debugTree)
	go func() {
		pm := http.NewServeMux()
		pm.HandleFunc("/pay", a.pay)
		pm.Handle("/metrics", promhttp.Handler())
		if err := http.ListenAndServe(*payAddr, pm); err != nil {
			panic(err)
		}
	}()
	slog.Info("checkout listening", "addr", *addr, "pay", *payAddr, "otel", *otelOn)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		panic(err)
	}
}

func (a *app) checkout(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
	ctx, span := a.tracer.Start(ctx, "POST /checkout")
	defer span.End()
	rootCtx := ctx
	traceID := span.SpanContext().TraceID().String()

	slow := r.URL.Query().Get("slow") == "1"
	if !slow && a.slowEvery > 0 && a.n.Add(1)%uint64(a.slowEvery) == 0 {
		slow = true
	}

	code := 200
	ctx, order := a.tracer.Start(ctx, "order.create")
	a.log.InfoContext(ctx, "checkout start", "user", r.URL.Query().Get("user"), "slow", slow)

	// ① 写订单主表：正常 8ms。
	_, dbw := a.tracer.Start(ctx, "db.insert orders")
	time.Sleep(8 * time.Millisecond)
	dbw.End()

	// ② 写审计表：这才是慢路径——等行锁 2.28s。
	ctxDB, dbu := a.tracer.Start(ctx, "db.update order_audit")
	wait := 2 * time.Millisecond
	if slow {
		wait = 2280 * time.Millisecond
		if a.breakJoin {
			a.log.Warn("db update slow", "table", "order_audit", "wait_ms", wait.Milliseconds())
		} else {
			a.log.WarnContext(ctxDB, "db update slow", "table", "order_audit", "wait_ms", wait.Milliseconds())
		}
	}
	time.Sleep(wait)
	dbu.End()

	// ③ 调支付：真的发一次 HTTP，traceparent 真的走网络。
	ctxPay, pay := a.tracer.Start(ctx, "payment.charge")
	req, _ := http.NewRequestWithContext(ctxPay, http.MethodPost, a.payURL, strings.NewReader(`{"order":"o-88213"}`))
	if a.otel && !a.breakPropagation {
		otel.GetTextMapPropagator().Inject(ctxPay, propagation.HeaderCarrier(req.Header))
	}
	if _, err := a.client.Do(req); err != nil {
		code = 502
		a.log.ErrorContext(ctxPay, "payment failed", "err", err)
	}
	pay.End()
	order.End()

	total := time.Since(start)
	a.dur.Observe(total.Seconds())
	a.reqs.WithLabelValues(fmt.Sprint(code)).Inc()
	a.log.InfoContext(rootCtx, "checkout done", "ms", total.Milliseconds(), "code", code)

	if slow {
		a.lastSlow.Store(traceID)
	}
	if code != 200 {
		span.SetStatus(codes.Error, "payment failed")
	}
	w.WriteHeader(code)
	fmt.Fprintln(w, "ok")
}

func (a *app) pay(w http.ResponseWriter, r *http.Request) {
	ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
	if a.otel {
		ctx, span := a.tracer.Start(ctx, "POST /pay")
		defer span.End()
		time.Sleep(60 * time.Millisecond)
		a.log.InfoContext(ctx, "payment charged", "order", "o-88213")
	} else {
		time.Sleep(60 * time.Millisecond)
	}
	fmt.Fprintln(w, "charged")
}

func (a *app) debugTree(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		id, _ = a.lastSlow.Load().(string)
	}
	if id == "" {
		http.Error(w, "还没有慢请求；先打一批流量，或带 ?id=<trace_id>", http.StatusNotFound)
		return
	}
	spans := a.store.tree(id)
	if len(spans) == 0 {
		http.Error(w, "没有这个 trace_id 的 span（链路关了？或者被采样丢了）", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(w, "trace %s（%d 个 span）\n", id, len(spans))
	for _, line := range render(spans) {
		fmt.Fprintln(w, line)
	}
}

// render 把一棵 span 树按父子关系打成缩进文本，父子关系用 Parent().SpanID() 找。
func render(spans []sdktrace.ReadOnlySpan) []string {
	byParent := map[string][]sdktrace.ReadOnlySpan{}
	ids := map[string]bool{}
	for _, sp := range spans {
		ids[sp.SpanContext().SpanID().String()] = true
	}
	for _, sp := range spans {
		byParent[sp.Parent().SpanID().String()] = append(byParent[sp.Parent().SpanID().String()], sp)
	}
	var roots []sdktrace.ReadOnlySpan
	for _, sp := range spans {
		if !ids[sp.Parent().SpanID().String()] {
			roots = append(roots, sp)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].StartTime().Before(roots[j].StartTime()) })

	var out []string
	var walk func(sp sdktrace.ReadOnlySpan, prefix string, last bool)
	walk = func(sp sdktrace.ReadOnlySpan, prefix string, last bool) {
		branch, next := "├─ ", prefix+"│  "
		if last {
			branch, next = "└─ ", prefix+"   "
		}
		ms := sp.EndTime().Sub(sp.StartTime()).Milliseconds()
		mark := ""
		if ms >= 1000 {
			mark = "  ← 慢"
		}
		out = append(out, fmt.Sprintf("%s%s%-30s %6dms%s", prefix, branch, sp.Name(), ms, mark))
		kids := byParent[sp.SpanContext().SpanID().String()]
		for i, k := range kids {
			walk(k, next, i == len(kids)-1)
		}
	}
	for _, root := range roots {
		out = append(out, fmt.Sprintf("%-32s %6dms", root.Name(), root.EndTime().Sub(root.StartTime()).Milliseconds()))
		kids := byParent[root.SpanContext().SpanID().String()]
		for i, k := range kids {
			walk(k, "", i == len(kids)-1)
		}
	}
	return out
}
