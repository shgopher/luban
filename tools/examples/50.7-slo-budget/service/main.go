// 50.7 SLO 与错误预算：一台「会按指令变坏」的结算服务。
//
// 它暴露三样东西：
//   - http_requests_total{route,code}：SLI 的原料，分子是 5xx，分母是所有请求；
//   - /healthz：健康检查。它必须被单独打上 route="/healthz" 标签，
//     才能被 SLO 的分母排除掉——这是本节最容易写错的一步；
//   - /admin/err：实验开关，不重启进程就能改错误率。
//
// 不把 order_id / user_id 放进标签：那会让基数爆炸，Prometheus 先挂。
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

var requests = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "http_requests_total",
	Help: "结算请求数，按路由与状态码分组。Counter 只增不减，比例一律用 rate() 算",
}, []string{"route", "code"})

type chaos struct {
	mu     sync.RWMutex
	errPct float64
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
	instance := flag.String("instance", "checkout-1", "实例名，写进日志")
	errPct := flag.Float64("err", 0.002, "初始错误率，0~1；0.002 表示 99.8% 成功")
	flag.Parse()

	c := &chaos{errPct: *errPct}

	mux := http.NewServeMux()
	mux.HandleFunc("/checkout", func(w http.ResponseWriter, r *http.Request) {
		code := "200"
		if rand.Float64() < c.get() {
			code = "503"
			time.Sleep(20 * time.Millisecond) // 失败通常比成功慢，这一条对延迟 SLI 很关键
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, "downstream unavailable")
		} else {
			time.Sleep(2 * time.Millisecond)
			fmt.Fprintf(w, "ok %s\n", *instance)
		}
		// 先计数再返回：实验里发出的每个请求都必须进指标，否则分子分母都少算
		requests.WithLabelValues("/checkout", code).Inc()
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
		// 健康检查也计数，但在 route 上单独区分；SLO 分母会把它排除
		requests.WithLabelValues("/healthz", "200").Inc()
	})

	mux.HandleFunc("/admin/err", func(w http.ResponseWriter, r *http.Request) {
		var v float64
		if _, err := fmt.Sscanf(r.URL.Query().Get("rate"), "%f", &v); err != nil || v < 0 || v > 1 {
			http.Error(w, "usage: /admin/err?rate=0.5", http.StatusBadRequest)
			return
		}
		c.set(v)
		fmt.Fprintf(w, "instance=%s error_rate=%.2f\n", *instance, v)
	})

	mux.Handle("/metrics", promhttp.Handler())

	log.Printf("checkout instance=%s on %s (initial error_rate=%.3f)", *instance, *addr, *errPct)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
