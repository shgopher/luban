// 50.5 告警：一台「会按指令变坏」的结算服务。
//
// 它只做两件事：暴露真实业务指标（请求数 / 错误码 / 延迟直方图），
// 以及留一个 /admin 口子，让实验能在指定时刻注入错误率。
// 告警规则只看这里的指标，不碰服务内部状态——这正是「只对症状报警」的前提。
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

var (
	// route / code 都是低基数标签：这里绝不能放 order_id、user_id。
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "结算请求数，按路由与 HTTP 状态码分组；Counter 只增不减，查询用 rate()",
	}, []string{"route", "code"})

	// 直方图存桶计数，跨实例可逐桶相加；SLO 判定点在 150ms，附近多放桶。
	latency = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "结算请求耗时；P99 只能按 le 合并后算，不能跨实例平均",
		Buckets: []float64{0.005, 0.01, 0.02, 0.03, 0.05, 0.075, 0.1, 0.15, 0.2, 0.3, 0.5, 1},
	}, []string{"route"})

	// 未来症状的原料：保持剩余空间以恒定速率下降，供 predict_linear 使用。
	diskAvail = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "node_filesystem_avail_bytes",
		Help: "实验用：/data 剩余字节数，按固定速率下降",
		ConstLabels: prometheus.Labels{
			"mountpoint": "/data",
			"instance":   "node-1",
		},
	})
)

type chaos struct {
	mu     sync.RWMutex
	errPct float64 // 0~1：请求返回 5xx 的概率
}

func (c *chaos) set(v float64) {
	c.mu.Lock()
	c.errPct = v
	c.mu.Unlock()
}

func (c *chaos) get() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.errPct
}

func main() {
	addr := flag.String("addr", ":9200", "监听地址")
	instance := flag.String("instance", "a", "实例名，写进指标标签")
	errPct := flag.Float64("err", 0.002, "初始错误率（0~1），模拟 99.8% 成功率")
	flag.Parse()

	c := &chaos{errPct: *errPct}

	// 磁盘每分钟掉 1%，用来演示「还剩多久写满」这一类未来症状。
	go func() {
		const total = 100 * 1024 * 1024 * 1024
		avail := float64(total)
		for range time.Tick(time.Second) {
			avail -= float64(total) * 0.01 / 60
			diskAvail.Set(avail)
		}
	}()

	http.HandleFunc("/checkout", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		code := "200"
		if rand.Float64() < c.get() {
			code = "503"
			time.Sleep(30 * time.Millisecond) // 失败路径通常更慢
			w.WriteHeader(http.StatusServiceUnavailable)
		} else {
			time.Sleep(2 * time.Millisecond)
			fmt.Fprintf(w, "ok %s\n", *instance)
		}
		requests.WithLabelValues("/checkout", code).Inc()
		latency.WithLabelValues("/checkout").Observe(time.Since(start).Seconds())
	})

	// 实验开关：只改内存里的概率，不重启进程，告警不会因为重启而「跳变」。
	http.HandleFunc("/admin/err", func(w http.ResponseWriter, r *http.Request) {
		var v float64
		if _, err := fmt.Sscanf(r.URL.Query().Get("rate"), "%f", &v); err != nil || v < 0 || v > 1 {
			http.Error(w, "usage: /admin/err?rate=0.5", http.StatusBadRequest)
			return
		}
		c.set(v)
		fmt.Fprintf(w, "instance=%s error_rate=%.2f\n", *instance, v)
	})

	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	http.Handle("/metrics", promhttp.Handler())

	log.Printf("checkout instance=%s listening on %s (error_rate=%.3f)", *instance, *addr, *errPct)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
