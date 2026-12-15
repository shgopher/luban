// 最小动态源站：返回带时间戳的 JSON（天然不可缓存），
// 用 ConnState 统计 nginx 到源站新建了多少条 TCP 连接，便于对比「复用/不复用」。
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

var conns atomic.Int64
var reqs atomic.Int64

func mode() string {
	b, _ := os.ReadFile("/tmp/mode")
	m := strings.TrimSpace(string(b))
	if m == "" {
		return "normal"
	}
	return m
}

func writeStats() {
	f, err := os.OpenFile("/tmp/stats", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%d %d\n", conns.Load(), reqs.Load())
	f.Close()
}

func main() {
	os.WriteFile("/tmp/mode", []byte("normal\n"), 0644)
	writeStats()

	http.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		n := reqs.Add(1)
		writeStats()
		switch mode() {
		case "down":
			w.Header().Set("X-Origin", "down")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "origin down\n")
			return
		case "slow":
			time.Sleep(8 * time.Second) // 超过 nginx proxy_read_timeout 5s，触发 504
		case "close":
			w.Header().Set("Connection", "close") // 主动断连：nginx 无法复用，下次必重连
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "{\"req\":%d,\"ts\":%d}\n", n, time.Now().UnixNano())
	})

	srv := &http.Server{
		Addr: "127.0.0.1:18080",
		ConnState: func(c net.Conn, s http.ConnState) {
			if s == http.StateNew { // 每条新 TCP 连接只记一次
				conns.Add(1)
				writeStats()
			}
		},
	}
	fmt.Println("origin ready on 127.0.0.1:18080")
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
