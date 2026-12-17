package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// 一个最小业务服务：既当 order（有下游），也当 inventory（没有下游）。
// SERVICE/VERSION 决定它在响应里怎么称呼自己；
// FORWARD=false 用来模拟“某个服务忘了把染色头带给下一跳”。
func main() {
	service := os.Getenv("SERVICE")
	version := os.Getenv("VERSION")
	downstream := os.Getenv("DOWNSTREAM") // 空 = 最后一跳
	forward := os.Getenv("FORWARD") != "false"
	client := &http.Client{Timeout: 2 * time.Second}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("x-canary")
		out := map[string]any{
			"service": service,
			"version": version,
			"recv":    got,
		}
		if downstream != "" {
			req, _ := http.NewRequest("GET", downstream+"/stock", nil)
			if forward && got != "" {
				req.Header.Set("x-canary", got) // 原样透传，不重新决定
			}
			resp, err := client.Do(req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				// 下游代理说 503，本服务如实往上报 502，不把错误包成 200
				http.Error(w, fmt.Sprintf("downstream %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), http.StatusBadGateway)
				return
			}
			out["forwarded"] = req.Header.Get("x-canary")
			var inv map[string]any
			if json.Unmarshal(body, &inv) == nil {
				out["downstream"] = inv
			} else {
				out["downstream"] = string(body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	_ = http.ListenAndServe(":8080", nil)
}