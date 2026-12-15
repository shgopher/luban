// 生产版：真实 Linux 上的入口限流服务。只依赖标准库，Ubuntu 24.04 / Go 1.24.5 实测。
// 演练前提：服务只监听 127.0.0.1，X-Forwarded-For 由可信代理写入，客户端不能直接到达本端口。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type limiter struct {
	mu         sync.Mutex
	quota      int
	ipLimit    int
	windowSec  int64
	curWindow  int64
	searchUsed int
	perIP      map[string]int
	key        string
}

func (l *limiter) reset(now int64) {
	if now != l.curWindow {
		l.curWindow = now
		l.searchUsed = 0
		l.perIP = map[string]int{}
	}
}

func (l *limiter) allowSearch(ip, whitelistKey string) (bool, string) {
	if l.key != "" && whitelistKey == l.key {
		return true, "whitelist"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reset(time.Now().Unix() / l.windowSec)
	l.searchUsed++
	if l.searchUsed > l.quota {
		return false, "interface"
	}
	return true, "ok"
}

func (l *limiter) allowPerIP(ip, whitelistKey string) (bool, string) {
	if l.key != "" && whitelistKey == l.key {
		return true, "whitelist"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reset(time.Now().Unix() / l.windowSec)
	l.perIP[ip]++
	if l.perIP[ip] > l.ipLimit {
		return false, "per-ip"
	}
	return true, "ok"
}

func main() {
	addr := os.Getenv("DDOS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18080"
	}
	quota, err := strconv.Atoi(os.Getenv("DDOS_QUOTA"))
	if err != nil || quota <= 0 {
		fmt.Fprintln(os.Stderr, "config error: DDOS_QUOTA must be a positive integer")
		os.Exit(2)
	}
	ipLimit, err := strconv.Atoi(os.Getenv("DDOS_IP_LIMIT"))
	if err != nil || ipLimit <= 0 {
		fmt.Fprintln(os.Stderr, "config error: DDOS_IP_LIMIT must be a positive integer")
		os.Exit(2)
	}
	windowSec := int64(60)
	if v := os.Getenv("DDOS_WINDOW_SEC"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n > 0 {
			windowSec = int64(n)
		}
	}
	l := &limiter{quota: quota, ipLimit: ipLimit, windowSec: windowSec, perIP: map[string]int{}, key: os.Getenv("DDOS_WHITELIST_KEY")}

	mux := http.NewServeMux()
	wrap := func(allow func(string, string) (bool, string), showUsed bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ip := r.Header.Get("X-Forwarded-For")
			if ip == "" {
				ip = r.RemoteAddr
			}
			ok, reason := allow(ip, r.Header.Get("X-Whitelist-Key"))
			log.Printf("path=%s ip=%s allow=%t reason=%s", r.URL.Path, ip, ok, reason)
			if !ok {
				w.Header().Set("Retry-After", "60")
				w.Header().Set("X-Block-Reason", reason)
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			if showUsed {
				l.mu.Lock()
				used := l.searchUsed
				l.mu.Unlock()
				w.Header().Set("X-Interface-Used", strconv.Itoa(used))
			}
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, `{"status":"ok"}`)
		}
	}
	mux.HandleFunc("/api/search-perip", wrap(l.allowPerIP, false))
	mux.HandleFunc("/api/search", wrap(l.allowSearch, true))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"search_used": l.searchUsed, "quota": l.quota, "ip_limit": l.ipLimit,
			"window_sec": l.windowSec, "per_ip": l.perIP,
		})
	})

	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		log.Printf("listening on %s quota=%d ip_limit=%d window=%ds", addr, quota, ipLimit, windowSec)
		if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
			log.Fatalf("serve failed: %v", e)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop
	log.Printf("server stopped")
	_ = srv.Close()
}
