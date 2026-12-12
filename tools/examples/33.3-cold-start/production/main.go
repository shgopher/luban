package main

// 生产版（本地可跑层）：用真实的 net/http 服务把 FaaS 平台的三种行为复现出来——
// 冷/热实例、预热请求鉴权、并发上限保护。它不是 AWS Lambda 的替代品，
// 只是在没有云账号时，让你能把失败路径真跑一遍。完整云配置见 template.yaml。

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

type state struct {
	mu       sync.Mutex
	warm     bool
	inFlight int
	max      int
	token    string
	coldMs   int
	warmMs   int
}

func (s *state) invoke(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.inFlight >= s.max {
		s.mu.Unlock()
		http.Error(w, "429 too many concurrent invocations\n", http.StatusTooManyRequests)
		return
	}
	s.inFlight++
	warm := s.warm
	s.warm = true // 实例留在内存里，下一次请求就是热请求
	s.mu.Unlock()

	latency := s.coldMs
	if warm {
		latency = s.warmMs
	}
	time.Sleep(time.Duration(latency) * time.Millisecond) // 用真实等待模拟冷启动耗时
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"cold": !warm, "latency_ms": latency, "tenant": r.Header.Get("X-Tenant"),
	})

	s.mu.Lock()
	s.inFlight--
	s.mu.Unlock()
}

func (s *state) warmUp(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Warm-Token") != s.token {
		http.Error(w, "403 invalid warm token\n", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	s.warm = true
	s.mu.Unlock()
	fmt.Fprintln(w, "warmed: instance kept alive")
}

func main() {
	max, _ := strconv.Atoi(os.Getenv("MAX_CONCURRENT"))
	if max <= 0 {
		max = 1
	}
	coldMs, _ := strconv.Atoi(os.Getenv("COLD_MS"))
	if coldMs <= 0 {
		coldMs = 800
	}
	warmMs, _ := strconv.Atoi(os.Getenv("WARM_MS"))
	if warmMs <= 0 {
		warmMs = 12
	}
	token := os.Getenv("WARM_TOKEN")
	if token == "" {
		token = "local-dev-token"
	}
	s := &state{max: max, token: token, coldMs: coldMs, warmMs: warmMs}
	mux := http.NewServeMux()
	mux.HandleFunc("/invoke", s.invoke)
	mux.HandleFunc("/warm", s.warmUp)
	srv := &http.Server{Addr: ":18080", Handler: mux, ReadHeaderTimeout: 2 * time.Second}
	log.Println("production demo listening on :18080")
	log.Fatal(srv.ListenAndServe())
}
