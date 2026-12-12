package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

// 业务进程：只写业务逻辑，没有 Redis / Kafka / 服务发现客户端。
// 状态、服务调用、发布订阅都通过 sidecar 的 HTTP API 完成。
func main() {
	appID := os.Getenv("APP_ID")
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/reserve", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(os.Stdout, "[%s] GET /reserve from %s\n", appID, r.Header.Get("X-Request-Id"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"service":%q,"path":"/reserve"}`, appID)
	})
	mux.HandleFunc("/dapr/subscribe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if appID == "order" {
			fmt.Fprintf(w, `[{"pubsubname":"pubsub","topic":"order.placed","route":"/orders"}]`)
			return
		}
		fmt.Fprint(w, `[]`)
	})
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(os.Stdout, "[%s] SUBSCRIBED /orders %s\n", appID, string(body))
		// 同时落盘一份，便于 run.sh 逐条核对（stdout 被 dapr 接管）。
		f, _ := os.OpenFile("/tmp/dapr-events.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if f != nil {
			fmt.Fprintf(f, "[%s] %s %s\n", appID, time.Now().Format("15:04:05"), string(body))
			f.Close()
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"app": appID})
	})

	log.Printf("%s listening on :%s", appID, port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
