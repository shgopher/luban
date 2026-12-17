package main

import (
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

var total, rejected, inflight atomic.Int64

func main() {
	// 模拟数据库连接池：同一时刻最多 4 个查询，每个查询占 20ms。
	// 按 Little 定律，这个资源的天花板 = 4 / 0.02s = 200 QPS。
	pool := make(chan struct{}, 4)
	const queryTime = 20 * time.Millisecond

	mux := http.NewServeMux()
	mux.HandleFunc("/order", func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		inflight.Add(1)
		defer inflight.Add(-1)
		select {
		case pool <- struct{}{}:
		case <-time.After(500 * time.Millisecond):
			rejected.Add(1)
			http.Error(w, "db pool timeout", http.StatusServiceUnavailable)
			return
		}
		defer func() { <-pool }()
		time.Sleep(queryTime)
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# TYPE http_requests_total counter\nhttp_requests_total %d\n", total.Load())
		fmt.Fprintf(w, "# TYPE order_rejected_total counter\norder_rejected_total %d\n", rejected.Load())
		fmt.Fprintf(w, "# TYPE order_inflight gauge\norder_inflight %d\n", inflight.Load())
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	fmt.Println("order-svc listening on", addr)
	if err := (&http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe(); err != nil {
		panic(err)
	}
}