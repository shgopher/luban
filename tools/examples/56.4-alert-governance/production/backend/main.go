// 模拟订单服务的指标端点：默认健康（1% 5xx，CPU 15%），
// 调 /break 后变成故障态（10% 5xx，CPU 92%），调 /fix 恢复。
package main

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

var (
	broken   atomic.Bool
	total500 atomic.Int64
	total200 atomic.Int64
)

func main() {
	http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		// 每次被抓取就累加一批"新请求"，让 Prometheus 的 rate() 有非零值。
		if broken.Load() {
			total500.Add(10)
			total200.Add(90)
		} else {
			total500.Add(1)
			total200.Add(99)
		}
		cpu := 0.15
		if broken.Load() {
			cpu = 0.92
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# TYPE http_requests_total counter\n")
		fmt.Fprintf(w, "http_requests_total{service=\"checkout\",code=\"500\"} %d\n", total500.Load())
		fmt.Fprintf(w, "http_requests_total{service=\"checkout\",code=\"200\"} %d\n", total200.Load())
		fmt.Fprintf(w, "# TYPE node_cpu_usage_ratio gauge\n")
		fmt.Fprintf(w, "node_cpu_usage_ratio{instance=\"node-1\"} %.2f\n", cpu)
	})
	http.HandleFunc("/break", func(w http.ResponseWriter, r *http.Request) {
		broken.Store(true)
		fmt.Fprintln(w, "broken=1")
	})
	http.HandleFunc("/fix", func(w http.ResponseWriter, r *http.Request) {
		broken.Store(false)
		fmt.Fprintln(w, "broken=0")
	})
	http.ListenAndServe(":9100", nil)
}