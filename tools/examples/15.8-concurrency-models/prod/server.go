// 生产版：把四种模型的失败模式放到一个真实 HTTP 服务里观测。
// 每条路径都能用 curl 复现；凡随机器浮动的绝对值一律换算成确定差值，
// 让本机 Go 1.27.1 / darwin 与远程 Go 1.24.5 / linux 的回显逐字一致。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

var (
	inflight int64 // 当前在途请求
	served   int64 // 已完成请求
)

func snapshot(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"inflight": atomic.LoadInt64(&inflight),
		"served":   atomic.LoadInt64(&served),
	})
}

// 路径一：两个 goroutine 互等 channel，无 select 兜底 —— 真死锁。
// 用 300ms context 超时做「可退」：等不到就撤，不让请求方永久挂住。
func deadlock(w http.ResponseWriter, r *http.Request) {
	atomic.AddInt64(&inflight, 1)
	defer atomic.AddInt64(&inflight, -1)
	ctx, cancel := context.WithTimeout(r.Context(), 300*time.Millisecond)
	defer cancel()

	a := make(chan struct{})
	b := make(chan struct{})
	result := make(chan string, 1)
	go func() { <-b; a <- struct{}{} }() // 等 b，再发 a
	go func() { <-a; b <- struct{}{} }() // 等 a，再发 b
	go func() { <-a; <-b; result <- "both-woke" }()

	select {
	case msg := <-result:
		fmt.Fprintln(w, "deadlock: "+msg)
	case <-ctx.Done():
		fmt.Fprintln(w, "deadlock: canceled by context ("+ctx.Err().Error()+")")
	}
	atomic.AddInt64(&served, 1)
}

// 路径二：无界 mailbox —— 生产者固定 60 条、消费者固定 3 条。
// 用 WaitGroup 等两边都结束再报积压，差值确定（60-3=57）。
var (
	mailMu  sync.Mutex
	mailbox []int
)

func mailboxRun(w http.ResponseWriter, _ *http.Request) {
	atomic.AddInt64(&inflight, 1)
	defer atomic.AddInt64(&inflight, -1)
	mailMu.Lock()
	mailbox = nil
	mailMu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // 快生产者：60 条，每条 1ms
		defer wg.Done()
		for i := 0; i < 60; i++ {
			time.Sleep(time.Millisecond)
			mailMu.Lock()
			mailbox = append(mailbox, 1)
			mailMu.Unlock()
		}
	}()
	go func() { // 慢消费者：3 条，每条 20ms
		defer wg.Done()
		for i := 0; i < 3; i++ {
			time.Sleep(20 * time.Millisecond)
			mailMu.Lock()
			if len(mailbox) > 0 {
				mailbox = mailbox[1:]
			}
			mailMu.Unlock()
		}
	}()
	wg.Wait()
	mailMu.Lock()
	depth := len(mailbox)
	mailMu.Unlock()
	fmt.Fprintf(w, "mailbox: produced=60 consumed=3 queued=%d (unbounded)\n", depth)
	atomic.AddInt64(&served, 1)
}

// 路径三：每请求一个永久阻塞的 goroutine（把「每请求一个 goroutine」当背压）。
// 报 spawn 差值，不报随机器浮动的绝对 goroutine 数。
func leak(w http.ResponseWriter, _ *http.Request) {
	atomic.AddInt64(&inflight, 1)
	defer atomic.AddInt64(&inflight, -1)
	n := 200
	before := runtime.NumGoroutine()
	for i := 0; i < n; i++ {
		go func() { <-make(chan struct{}) }() // 永不结束
	}
	time.Sleep(10 * time.Millisecond)
	after := runtime.NumGoroutine()
	fmt.Fprintf(w, "leak: spawned=%d goroutine_delta=%d (never exit)\n", n, after-before)
	atomic.AddInt64(&served, 1)
}

// 路径四：有界队列（信号量=1）+ context 取消 —— 推荐做法与「可退」开关。
// occupy 显式占住唯一槽位，bounded 必然走 503；release 释放后可正常服务。
var sem = make(chan struct{}, 1)

func occupy(w http.ResponseWriter, _ *http.Request) {
	select {
	case sem <- struct{}{}:
		fmt.Fprintln(w, "occupy: slot taken")
	default:
		fmt.Fprintln(w, "occupy: already taken")
	}
}

func release(w http.ResponseWriter, _ *http.Request) {
	select {
	case <-sem:
		fmt.Fprintln(w, "release: slot freed")
	default:
		fmt.Fprintln(w, "release: slot was free")
	}
}

func bounded(w http.ResponseWriter, r *http.Request) {
	atomic.AddInt64(&inflight, 1)
	defer atomic.AddInt64(&inflight, -1)
	ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
	defer cancel()
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
		fmt.Fprintln(w, "bounded: served")
	case <-ctx.Done():
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintln(w, "bounded: rejected ("+ctx.Err().Error()+")")
	}
	atomic.AddInt64(&served, 1)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/snapshot", snapshot)
	mux.HandleFunc("/deadlock", deadlock)
	mux.HandleFunc("/mailbox", mailboxRun)
	mux.HandleFunc("/leak", leak)
	mux.HandleFunc("/occupy", occupy)
	mux.HandleFunc("/release", release)
	mux.HandleFunc("/bounded", bounded)
	addr := "127.0.0.1:18081"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	fmt.Fprintf(os.Stderr, "listening %s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintln(os.Stderr, "listen error:", err)
		os.Exit(2)
	}
}
