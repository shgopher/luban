// 订单服务的最小上游：给网关实验提供 200 / 慢响应 / 500 三种行为。
// 不是生产代码，只用来让网关的 401、429、504、503 有真实来源。
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", handle)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	log.Println("order service listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func handle(w http.ResponseWriter, r *http.Request) {
	// APISIX 用 proxy-rewrite 去掉了 /api；Kong 保留原路径。两种都接受。
	p := strings.TrimPrefix(r.URL.Path, "/api")
	switch {
	case strings.HasSuffix(p, "/slow"):
		time.Sleep(2 * time.Second)
	case strings.HasSuffix(p, "/fail"):
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"upstream failed"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"path":     r.URL.Path,
		"consumer": r.Header.Get("X-Consumer-Username"),
		"served":   time.Now().Format(time.RFC3339Nano),
	})
}
