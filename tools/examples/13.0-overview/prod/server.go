// 13.0 生产版：五道闸按顺序落在一个真实的 HTTP 服务上。
// 启动先过基线；请求依次过限流（抗量）、内容检查（检查）、凭证校验（凭证）。
// 监听地址写死在配置里，只有回环地址才允许启动（减面）。
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

type config struct {
	bind    string
	apiKey  string
	nextKey string
	rate    int
	mode    string
	path    string
}

func load(path string) (config, error) {
	cfg := config{path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "BIND":
			cfg.bind = kv[1]
		case "API_KEY":
			cfg.apiKey = kv[1]
		case "NEXT_KEY":
			cfg.nextKey = kv[1]
		case "RATE":
			fmt.Sscanf(kv[1], "%d", &cfg.rate)
		case "MODE":
			cfg.mode = kv[1]
		}
	}
	return cfg, nil
}

func baseline(cfg config) bool {
	ok := true
	st, err := os.Stat(cfg.path)
	if err != nil || st.Mode().Perm() != 0600 {
		fmt.Println("BASELINE FAIL: config mode must be 0600")
		ok = false
	}
	if !strings.HasPrefix(cfg.bind, "127.0.0.1:") {
		fmt.Println("BASELINE FAIL: bind must be loopback (127.0.0.1)")
		ok = false
	}
	if len(cfg.apiKey) < 16 {
		fmt.Println("BASELINE FAIL: api key too short")
		ok = false
	}
	if cfg.mode != "strict" {
		fmt.Println("BASELINE FAIL: mode must be strict")
		ok = false
	}
	return ok
}

func main() {
	path := flag.String("config", "config.good.env", "config file")
	checkOnly := flag.Bool("check-only", false, "run baseline checks and exit")
	flag.Parse()

	cfg, err := load(*path)
	if err != nil {
		fmt.Println("CONFIG FAIL:", err)
		os.Exit(2)
	}
	if !baseline(cfg) {
		os.Exit(2)
	}
	if *checkOnly {
		fmt.Printf("BASELINE OK: mode=0600 bind=loopback key_len=%d strict\n", len(cfg.apiKey))
		return
	}

	var mu sync.Mutex
	hits := map[string]int{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			fmt.Fprintln(w, "ok")
			return
		}
		if r.URL.Path != "/query" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprintln(w, "not found")
			return
		}

		// 抗量：同一「来源 + 凭证」超过配置阈值就 429，先于内容检查。
		// 按凭证分桶是为了让实验里不同角色互不干扰；真实网关可按来源或租户分桶。
		bucket := ip + "|" + r.Header.Get("X-Api-Key")
		mu.Lock()
		hits[bucket]++
		n := hits[bucket]
		mu.Unlock()
		if n > cfg.rate {
			w.Header().Set("X-Block-Reason", "rate")
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintln(w, "blocked:rate")
			return
		}

		// 检查：只认两类载荷，演示「先查内容」的位置，不冒充完整规则集。
		q := strings.ToLower(r.URL.Query().Get("q"))
		if strings.Contains(q, "union select") || strings.Contains(q, "../") {
			w.Header().Set("X-Block-Reason", "waf")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprintln(w, "blocked:waf")
			return
		}

		// 凭证：新旧两把钥匙重叠期内都放行；只留新钥匙时旧客户端立刻失效。
		key := r.Header.Get("X-Api-Key")
		if key != cfg.apiKey && (cfg.nextKey == "" || key != cfg.nextKey) {
			w.Header().Set("X-Block-Reason", "credential")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprintln(w, "blocked:credential")
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "allowed")
	})

	srv := &http.Server{Addr: cfg.bind, Handler: handler}
	go func() {
		fmt.Println("listening", cfg.bind)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Println("serve fail:", err)
		}
	}()

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT)
	<-ch
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	fmt.Println("shutdown ok")
}
