package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// 生产版：一个真实 HTTP 服务如何把 15.6 的四种原语接在一起。
// 请求 ctx 负责取消；cap=2 的 channel 负责背压；Mutex 保护计数；WaitGroup 收工。
type job struct {
	ctx context.Context
	ms  int
	res chan<- error
}

var (
	jobs    = make(chan job, 2) // 容量 2：满时走 429，不把请求堆进内存
	mu      sync.Mutex
	doneCnt int
)

func worker(id int, wg *sync.WaitGroup) {
	defer wg.Done()
	for j := range jobs { // jobs 关闭后自然退出
		t := time.NewTimer(time.Duration(j.ms) * time.Millisecond)
		select {
		case <-j.ctx.Done(): // 客户端断开 / 超时：立刻放手
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
			fmt.Printf("worker %d canceled: %v\n", id, j.ctx.Err())
			j.res <- j.ctx.Err()
		case <-t.C:
			mu.Lock()
			doneCnt++
			mu.Unlock()
			fmt.Printf("worker %d done: %dms\n", id, j.ms)
			j.res <- nil
		}
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms < 0 || ms > 5000 {
		http.Error(w, "bad ms", http.StatusBadRequest)
		return
	}
	res := make(chan error, 1) // 缓冲 1：即使调用方断开，worker 也能把结果写出去
	select {
	case jobs <- job{ctx: r.Context(), ms: ms, res: res}: // 背压点：队列满就不接
	default:
		http.Error(w, "busy", http.StatusTooManyRequests)
		return
	}
	if err := <-res; err != nil {
		http.Error(w, err.Error(), 499) // 客户端已不在等，状态码只为留痕
		return
	}
	fmt.Fprintf(w, "ok ms=%d\n", ms)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go worker(i, &wg)
	}

	srv := &http.Server{
		Addr:              "127.0.0.1:18080",
		Handler:           http.HandlerFunc(handler),
		ReadHeaderTimeout: 2 * time.Second,
	}
	go func() {
		fmt.Println("listening on 127.0.0.1:18080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Println("serve error:", err)
		}
	}()

	<-ctx.Done()
	// 收尾不能复用已取消的 ctx：换一个新的、带超时的 ctx。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	close(jobs) // 发送方关闭：所有 worker 退出后才算真正停完
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("shutdown ok done=%d\n", doneCnt)
}
