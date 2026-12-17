package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

// 生产版里的“订单服务”替身：只暴露一条错误率指标，供 Prometheus 每 1s 抓一次。
func main() {
	ratio := os.Getenv("ORDER_ERROR_RATIO")
	if ratio == "" {
		ratio = "0.12"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintf(w, "# HELP order_error_ratio 订单接口 5xx 比例（0~1）\n")
		fmt.Fprintf(w, "# TYPE order_error_ratio gauge\n")
		fmt.Fprintf(w, "order_error_ratio %s\n", ratio)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	log.Printf("order metrics listening on :9101, order_error_ratio=%s", ratio)
	log.Fatal(http.ListenAndServe(":9101", mux))
}