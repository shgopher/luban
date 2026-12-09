// 50.6 看板设计：一台「流量与故障都可控」的结算服务。
//
// 它暴露的是看板真正会用到的那几类信号：请求数（速率）、错误码（错误率）、
// 延迟直方图（分位与热图）、连接池（饱和度）、部署时间（变更对齐）。
// 流量是合成的，但指标语义、标签基数和 PromQL 的形状与生产一致。
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type route struct {
	name   string
	weight int
	base   float64 // 基线延迟（秒）
}

var routes = []route{
	{"/checkout", 40, 0.045},
	{"/cart", 20, 0.012},
	{"/product", 25, 0.008},
	{"/search", 10, 0.025},
	{"/pay", 5, 0.060},
}

var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "结算请求数，按路由与状态码分组；看板上的速率、错误率、5xx 构成都从这里来",
	}, []string{"route", "code"})

	latency = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "请求耗时直方图；分位数与热图都按 le 桶计算，不能跨实例平均",
		Buckets: []float64{0.002, 0.005, 0.01, 0.02, 0.03, 0.05, 0.075, 0.1, 0.15, 0.2, 0.3, 0.5, 1},
	}, []string{"route"})

	poolInUse = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "db_conn_pool_in_use",
		Help: "实验用：当前占用的数据库连接数（饱和度信号）",
	})
	poolMax = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "db_conn_pool_max",
		Help: "实验用：连接池上限，分母",
	})

	deployAt = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "app_deploy_timestamp_seconds",
		Help: "最近一次发布的 Unix 秒；看板用它回答「刚才改了什么」",
	}, []string{"version"})

	buildInfo = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "app_build_info",
		Help: "永远为 1，版本号放在标签里，方便 join 与筛选",
	}, []string{"version"})
)

type chaos struct {
	mu     sync.RWMutex
	errPct float64
	slow   float64
}

func (c *chaos) setErr(v float64)  { c.mu.Lock(); c.errPct = v; c.mu.Unlock() }
func (c *chaos) setSlow(v float64) { c.mu.Lock(); c.slow = v; c.mu.Unlock() }
func (c *chaos) get() (float64, float64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.errPct, c.slow
}

func main() {
	addr := flag.String("addr", ":9210", "监听地址")
	instance := flag.String("instance", "a", "实例名，写进指标标签")
	version := flag.String("version", "v3.2.1", "当前版本号")
	errPct := flag.Float64("err", 0.0001, "初始错误率（0~1）")
	rps := flag.Float64("rps", 70, "每实例合成请求速率")
	flag.Parse()

	c := &chaos{errPct: *errPct}

	// 部署时间：启动即视为一次发布，之后可由 /admin/deploy 更新。
	start := time.Now()
	deployAt.WithLabelValues(*version).Set(float64(start.Unix()))
	buildInfo.WithLabelValues(*version).Set(1)

	// 连接池在 55%~85% 之间缓慢游走，给「饱和度」面板一个看得到变化的信号。
	poolMax.Set(100)
	go func() {
		v := 62.0
		for range time.Tick(time.Second) {
			v += rand.Float64()*4 - 2
			if v < 50 {
				v = 50
			}
			if v > 90 {
				v = 90
			}
			poolInUse.Set(v)
		}
	}()

	// 合成流量：每 5ms 一次，按权重选路由，按错误率决定 5xx。
	go func() {
		// 一个实例每秒 *rps 次请求；5ms 只是 ticker 的最小粒度。
		interval := time.Duration(float64(time.Second) / *rps)
		if interval < time.Millisecond {
			interval = time.Millisecond
		}
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for range tick.C {
			ep, slow := c.get()
			r := pick()
			code := "200"
			if rand.Float64() < ep {
				code = "500"
			}
			requests.WithLabelValues(r.name, code).Inc()

			// 延迟 = 基线 × 抖动；注入 slow 后整体右移，用来演示「分布迁移」。
			d := r.base * (0.6 + rand.Float64()*0.8) * (1 + slow)
			if rand.Float64() < 0.01 { // 1% 长尾
				d *= 4
			}
			latency.WithLabelValues(r.name).Observe(d)
		}
	}()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/admin/err", func(w http.ResponseWriter, r *http.Request) {
		var v float64
		fmt.Sscanf(r.URL.Query().Get("rate"), "%f", &v)
		c.setErr(v)
		fmt.Fprintf(w, "err=%.3f\n", v)
	})
	mux.HandleFunc("/admin/slow", func(w http.ResponseWriter, r *http.Request) {
		var v float64
		fmt.Sscanf(r.URL.Query().Get("factor"), "%f", &v)
		c.setSlow(v)
		fmt.Fprintf(w, "slow=%.3f\n", v)
	})
	mux.HandleFunc("/admin/deploy", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("version")
		if v == "" {
			v = "v3.2.2"
		}
		deployAt.WithLabelValues(v).Set(float64(time.Now().Unix()))
		buildInfo.WithLabelValues(v).Set(1)
		fmt.Fprintf(w, "deployed %s at %s\n", v, time.Now().Format(time.RFC3339))
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })

	log.Printf("instance=%s version=%s rps=%.0f addr=%s", *instance, *version, *rps, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func pick() route {
	total := 0
	for _, r := range routes {
		total += r.weight
	}
	n := rand.IntN(total)
	for _, r := range routes {
		if n < r.weight {
			return r
		}
		n -= r.weight
	}
	return routes[0]
}
