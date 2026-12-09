// 生产层：一个真的用 client_golang 埋点的服务，让 Prometheus 3.5.0 抓走。
// 同一份程序通过参数扮演四种实例：
//
//	-A/-B  正常实例（-slow-every 100 / 50）
//	-C     桶很粗的实例（-coarse）
//	-D     标签爆炸的实例（-leak -users 50000）
//
// 指标名、标签、桶边界都按正文的约定来：Counter 带 route/code，
// Histogram 带 route，Summary 单独一个名字（它不能和 Histogram 合并）。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// 细桶：在 SLO 判定点（P99 目标 150ms）附近加密，相邻桶比值约 1.5。
var fineBuckets = []float64{0.005, 0.0075, 0.010, 0.015, 0.020, 0.030, 0.050, 0.075, 0.100, 0.120, 0.150, 0.180, 0.220, 0.250, 0.300, 0.400, 0.500, 1}

// 粗桶：相邻桶比值约 2.5，用来看「桶太粗，分位数会错多少」。
var coarseBuckets = []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 10}

type app struct {
	requests  *prometheus.CounterVec
	latency   *prometheus.HistogramVec
	summary   *prometheus.SummaryVec
	inflightG prometheus.Gauge
	queueG    prometheus.Gauge
	routeN    sync.Map // route -> *atomic.Uint64，按路由分别计数
	byUser    *prometheus.CounterVec
	slowEvery int
	slow      time.Duration
	serial    atomic.Uint64
	inflight  atomic.Int64
	baseURL   string
}

func main() {
	addr := flag.String("addr", ":9101", "监听地址")
	slowEvery := flag.Int("slow-every", 50, "每 N 个 /checkout 请求注入一个慢请求（50=2%，33≈3%）")
	slowMs := flag.Int("slow-ms", 115, "慢请求耗时（毫秒）")
	coarse := flag.Bool("coarse", false, "换成粗桶（比值约 2.5）")
	leak := flag.Bool("leak", false, "给指标加 user_id 标签，演示基数爆炸")
	users := flag.Int("users", 50000, "-leak 时预创建的 user_id 取值个数")
	qps := flag.Int("qps", 300, "后台模拟的请求速率；0 表示只响应 /checkout")
	metricsDelay := flag.Duration("metrics-delay", 0, "暴露 /metrics 前故意等待，演示抓取超时")
	flag.Parse()

	buckets := fineBuckets
	if *coarse {
		buckets = coarseBuckets
	}

	a := &app{
		slowEvery: *slowEvery,
		slow:      time.Duration(*slowMs) * time.Millisecond,
		baseURL:   "http://127.0.0.1" + *addr,
		requests: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "按路由与状态码分组的请求数；Counter 只增不减，查询用 rate()",
		}, []string{"route", "code"}),
		latency: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "请求耗时分布；Histogram 存桶计数，可跨实例逐桶相加",
			Buckets: buckets,
		}, []string{"route"}),
		// Summary 在客户端就把分位数算死了：这里故意两个实例都开，
		// 用来演示「服务端拿到的只是一个数，没法合并」。
		summary: promauto.NewSummaryVec(prometheus.SummaryOpts{
			Name:       "http_request_duration_seconds_summary",
			Help:       "客户端算好的分位数；多实例不可合并，仅作反例",
			Objectives: map[float64]float64{0.5: 0.01, 0.9: 0.01, 0.99: 0.01},
		}, []string{"route"}),
		inflightG: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "当前正在处理的请求数；饱和度信号，接近上限就会排队",
		}),
		queueG: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "worker_queue_depth",
			Help: "工作队列积压长度；比 CPU 更早暴露饱和",
		}),
	}
	if *leak {
		a.byUser = promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_by_user_total",
			Help: "反例：把 user_id 当标签，每个用户一条序列",
		}, []string{"route", "user_id"})
		for i := 0; i < *users; i++ {
			a.byUser.WithLabelValues("/checkout", "u"+strconv.Itoa(i)).Add(1)
		}
		log.Printf("leak 模式：预创建 %d 条 user_id 序列", *users)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/checkout", a.handle("/checkout"))
	mux.HandleFunc("/cart", a.handle("/cart"))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/metrics", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if *metricsDelay > 0 {
			time.Sleep(*metricsDelay) // 模拟大基数下 /metrics 渲染变慢
		}
		promhttp.Handler().ServeHTTP(w, r)
	}))

	if *qps > 0 {
		go a.generate(*qps)
	}
	log.Printf("listening on %s（slow-every=%d, buckets=%d, leak=%v, qps=%d）",
		*addr, *slowEvery, len(buckets), *leak, *qps)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// handle 模拟一次请求：1/N 的请求走慢路径，其余走缓存。
// 慢请求按计数节奏确定性地出现，方便把「查询结果」与「设计分布」对上。
func (a *app) handle(route string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cur := a.inflight.Add(1)
		defer a.inflight.Add(-1)
		a.inflightG.Set(float64(cur))
		a.queueG.Set(float64(cur * 3))

		n := a.next(route)
		d := 8 * time.Millisecond
		code := "200"
		if route == "/checkout" && a.slowEvery > 0 && n%uint64(a.slowEvery) == 0 {
			d = a.slow
		}
		// 每 37 个请求错 1 个：错误率约 2.7%，让 code 维度有东西可分。
		if n%37 == 0 {
			code = "500"
		}
		start := time.Now()
		time.Sleep(d) // 真实系统里这里是 DB / 下游调用

		// 用真实测到的耗时入桶（sleep 之外还有调度开销），不是用设计值。
		a.observe(route, time.Since(start), code)
		if route == "/checkout" && code == "500" {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprintln(w, `{"error":"inventory_timeout"}`)
			return
		}
		fmt.Fprintf(w, `{"route":%q,"latency_ms":%d}`+"\n", route, d.Milliseconds())
	}
}

// generate 打真实 HTTP 请求，四台实例用同样的 qps，合并时才谈得上等权。
// 用并发发送而不是串行：串行会被慢请求堵住，实测只有 50–80 qps。
func (a *app) generate(qps int) {
	tick := time.NewTicker(time.Second / time.Duration(qps))
	defer tick.Stop()
	client := &http.Client{Timeout: 3 * time.Second}
	sem := make(chan struct{}, 64)
	var i int
	for range tick.C {
		i++
		route := "/checkout"
		if i%5 == 0 { // 20% 走购物车
			route = "/cart"
		}
		sem <- struct{}{}
		go func(route string) {
			defer func() { <-sem }()
			resp, err := client.Get(a.baseURL + route)
			if err == nil {
				_ = resp.Body.Close()
			}
		}(route)
	}
}

// observe 是所有请求共用的埋点入口：Counter 记次数，Histogram/Summary 记分布。
func (a *app) observe(route string, d time.Duration, code string) {
	a.requests.WithLabelValues(route, code).Inc()
	a.latency.WithLabelValues(route).Observe(d.Seconds())
	a.summary.WithLabelValues(route).Observe(d.Seconds())
}

// next 按路由分别计数：慢请求只按 /checkout 自己的第 N 个算，
// 否则购物车请求会把慢请求比例稀释，P99 就和设计值对不上。
func (a *app) next(route string) uint64 {
	v, _ := a.routeN.LoadOrStore(route, &atomic.Uint64{})
	return v.(*atomic.Uint64).Add(1)
}
