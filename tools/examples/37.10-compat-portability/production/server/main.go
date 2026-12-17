// 生产版服务：同一份数据提供 v1 / v2 两个 HTTP 版本；v1 带废弃响应头，v2 可被开关回退。
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "18080"
	}
	enableV2 := os.Getenv("ENABLE_V2") != "0"
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/order", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Deprecation", "true")
		w.Header().Set("Sunset", "Sat, 31 Dec 2026 23:59:59 GMT")
		w.Header().Set("Link", `</v2/order>; rel="successor-version"`)
		fmt.Fprint(w, `{"id":"A1","amount":100}`)
	})
	mux.HandleFunc("/v2/order", func(w http.ResponseWriter, r *http.Request) {
		if !enableV2 {
			w.Header().Set("X-Rollback", "v2-disabled")
			http.Error(w, `{"error":"v2 disabled"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"A1","amount":100,"currency":"CNY"}`)
	})
	mux.HandleFunc("/v3/order", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"unsupported version"}`, http.StatusNotFound)
	})
	log.Printf("listening :%s enable_v2=%v", port, enableV2)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}
