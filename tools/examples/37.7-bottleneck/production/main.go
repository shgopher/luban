// 37.7 生产版：真实 net/http 服务 + 真实 HTTP 客户端，DB 并发上限用信号量钉死。
// 用法：go run ./production（从 37.7-bottleneck 目录运行）
// 可调环境变量：DB_SLOTS（默认 8）、WORKERS（客户端并发，默认 64）、RATE_QPS（默认 2500）、
//
//	SECONDS（默认 3）、STRICT_LIMIT（默认 1；0 = 降级返回 200 + X-Degraded）
package main

import (
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"
)

func envInt(name string, def int) int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("invalid %s: %v", name, err)
	}
	return n
}

func main() {
	slots := envInt("DB_SLOTS", 8)
	workers := envInt("WORKERS", 64)
	rate := envInt("RATE_QPS", 2500)
	seconds := envInt("SECONDS", 3)
	strict := os.Getenv("STRICT_LIMIT") != "0"
	if slots < 0 || workers < 1 || rate < 1 || seconds < 1 {
		log.Fatal("需要 DB_SLOTS>=0、WORKERS>=1、RATE_QPS>=1、SECONDS>=1")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	var sem chan struct{}
	if slots > 0 {
		sem = make(chan struct{}, slots)
	}
	var mu sync.Mutex
	var latencies []float64
	var okCount, rejCount, degCount int64

	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sem != nil {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			default:
				mu.Lock()
				if strict {
					rejCount++
				} else {
					degCount++
				}
				mu.Unlock()
				if strict {
					w.Header().Set("X-Limit", "db-slots")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte("db slots exhausted"))
				} else {
					w.Header().Set("X-Degraded", "1")
					_, _ = w.Write([]byte("degraded"))
				}
				return
			}
		}
		start := time.Now()
		time.Sleep(5 * time.Millisecond) // 模拟一次真实 DB 往返的服务时间
		mu.Lock()
		latencies = append(latencies, float64(time.Since(start))/float64(time.Millisecond))
		okCount++
		mu.Unlock()
		_, _ = w.Write([]byte("ok"))
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	client := &http.Client{Transport: &http.Transport{
		MaxIdleConns: workers, MaxIdleConnsPerHost: workers, MaxConnsPerHost: workers,
	}}
	url := "http://" + ln.Addr().String() + "/order"
	fmt.Printf("真实 HTTP 服务 %s；DB 并发上限 %d，客户端并发 %d，开环注入 %d QPS，持续 %ds\n",
		url, slots, workers, rate, seconds)

	var wg sync.WaitGroup
	ticker := time.NewTicker(time.Second / time.Duration(rate))
	defer ticker.Stop()
	beg := time.Now()
	for range ticker.C {
		if time.Since(beg) >= time.Duration(seconds)*time.Second {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(url)
			if err != nil {
				mu.Lock()
				degCount++
				mu.Unlock()
				return
			}
			defer resp.Body.Close()
			// 降级响应已在服务端计数；这里把响应体读完，好让连接能复用。
			_, _ = io.Copy(io.Discard, resp.Body)
		}()
	}
	wg.Wait()
	dur := time.Since(beg).Seconds()

	mu.Lock()
	sorted := append([]float64(nil), latencies...)
	okN, rejN, degN := okCount, rejCount, degCount
	mu.Unlock()
	sort.Float64s(sorted)
	p := func(q float64) float64 {
		if len(sorted) == 0 {
			return 0
		}
		return sorted[int(math.Ceil(q*float64(len(sorted))))-1]
	}
	okQPS := float64(okN) / dur
	util := 0.0
	if slots > 0 {
		util = okQPS * 0.005 / float64(slots) * 100
	}
	errRate := float64(rejN+degN) / float64(okN+rejN+degN+1)
	verdict := "未打满"
	switch {
	case errRate > 0.01:
		verdict = "有错误：已经打满"
	case p(0.99) > 3*p(0.5):
		verdict = "有排队：已过拐点"
	}
	fmt.Printf("结果：成功 %d 条（%.0f QPS），429 %d 条，降级/失败 %d 条；错误率 %.1f%%；db 利用率≈%.0f%%\n",
		okN, okQPS, rejN, degN, errRate*100, util)
	fmt.Printf("延迟（只统计成功请求）：p50 %.1f ms，p99 %.1f ms；USE 判定：%s\n", p(0.5), p(0.99), verdict)
}
