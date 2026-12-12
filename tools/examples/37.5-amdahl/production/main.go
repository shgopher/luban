// 生产版：一个真的 HTTP 服务 + 从外部并发压测，反推串行占比 p。
// 串行段用一把互斥锁模拟「单行库存扣减」，并行段是纯 CPU 计算。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

const (
	serialIter = 40_000 // 串行段：持锁做的工作
	parIter    = 160_000 // 并行段：各请求独立做的工作 → p = 0.8
)

var (
	mu   sync.Mutex
	sink uint64
)

func work(iters int) float64 {
	x := 0.0
	for i := 0; i < iters; i++ {
		x += math.Sqrt(float64(i))
	}
	return x
}

func handler(w http.ResponseWriter, r *http.Request) {
	mu.Lock()              // 串行资源：同一时刻只有一个请求能进
	v := work(serialIter)
	mu.Unlock()
	v += work(parIter)     // 并行资源：各请求各算各的
	atomic.AddUint64(&sink, uint64(v*1000))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"ok": "1"})
}

func inferP(s float64, n int) float64 {
	return float64(n) * (s - 1) / (float64(n-1) * s)
}

// drive 用 n 路并发打压 d 时长，返回吞吐 QPS。
func drive(url string, n int, d time.Duration) float64 {
	deadline := time.Now().Add(d)
	var total int64
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Timeout: 5 * time.Second}
			for time.Now().Before(deadline) {
				resp, err := client.Get(url)
				if err != nil {
					log.Printf("请求失败: %v", err)
					continue
				}
				resp.Body.Close()
				atomic.AddInt64(&total, 1)
			}
		}()
	}
	wg.Wait()
	return float64(total) / d.Seconds()
}

func main() {
	runtime.GOMAXPROCS(4)
	addr := ":18085"
	if v := os.Getenv("ADDR"); v != "" {
		addr = v
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/work", handler)
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		log.Printf("服务启动 %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("启动失败: %v", err)
		}
	}()
	time.Sleep(200 * time.Millisecond)
	url := "http://127.0.0.1" + addr + "/work"
	if os.Getenv("ADDR") != "" { // 外部地址时用传入 host
		url = "http://" + os.Getenv("ADDR") + "/work"
	}
	fmt.Printf("p 真值 = %.3f（并行段 %d / 总 %d 迭代，1/(1-p)=%.2f）\n\n",
		float64(parIter)/float64(serialIter+parIter), parIter, serialIter+parIter, 5.0)
	fmt.Printf("%-6s %-12s %-10s %s\n", "并发", "吞吐(QPS)", "加速比", "反推p")
	var q1 float64
	for _, n := range []int{1, 2, 4} {
		q := drive(url, n, 1500*time.Millisecond)
		if n == 1 {
			q1 = q
		}
		fmt.Printf("%-6d %-12.1f %-10.2f ", n, q, q/q1)
		if n > 1 {
			fmt.Printf("%.3f", inferP(q/q1, n))
		}
		fmt.Println()
	}
	srv.Close()
}
