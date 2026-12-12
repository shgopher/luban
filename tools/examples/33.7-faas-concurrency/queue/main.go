package main

// queue —— 把 Knative 的 containerConcurrency（硬限制）在单机上复刻出来：
// 超过并发度的请求进队列（queue-proxy 的行为），观察「等」与「算」在队列上的差别。
//
// 跑法：go run . -c 1 -kind io    /    go run . -c 10 -kind cpu
//   -c     单实例并发度（同时放几个请求进容器）
//   -kind  io = 每请求等 150ms（可被重叠）；cpu = 每请求忙 50ms（不可被重叠）
import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"time"
)

const (
	ioWait = 150 * time.Millisecond
	cpuJob = 50 * time.Millisecond
	totalReqs = 20
)

// cpuMu 模拟「一个实例只分到一份 CPU」：进来了也要排队用这唯一一份，计算不能重叠。
var cpuMu sync.Mutex

func burn(d time.Duration) {
	cpuMu.Lock()
	defer cpuMu.Unlock()
	end := time.Now().Add(d)
	for time.Now().Before(end) { // 真占 CPU，不让出
	}
}

func main() {
	c := flag.Int("c", 1, "单实例并发度")
	kind := flag.String("kind", "io", "io 或 cpu")
	flag.Parse()

	gate := make(chan struct{}, *c) // 容量为 c 的信号量＝并发硬限制
	var results []time.Duration
	var mu sync.Mutex
	var maxInFlight, queued int

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case gate <- struct{}{}:
		default:
			mu.Lock()
			queued++
			mu.Unlock()
			gate <- struct{}{} // 队列里等到有空位
		}
		defer func() { <-gate }()

		mu.Lock()
		if len(gate) > maxInFlight { maxInFlight = len(gate) }
		mu.Unlock()

		start := time.Now()
		if *kind == "io" {
			time.Sleep(ioWait) // 等待期间让出，别的请求能进来
		} else {
			burn(cpuJob) // 计算不让出，占满一份 CPU
		}
		mu.Lock()
		results = append(results, time.Since(start))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(h)
	defer srv.Close()

	var wg sync.WaitGroup
	begin := time.Now()
	for i := 0; i < totalReqs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := srv.Client().Get(srv.URL)
			if err == nil { resp.Body.Close() }
		}()
	}
	wg.Wait()
	wall := time.Since(begin)

	sort.Slice(results, func(i, j int) bool { return results[i] < results[j] })
	p50 := results[len(results)*50/100]
	p99 := results[len(results)*99/100]
	fmt.Printf("kind=%-3s c=%-3d 请求=%d 峰值并发=%d 排队=%d 墙钟=%v p50=%v p99=%v\n",
		*kind, *c, totalReqs, maxInFlight, queued, wall.Round(time.Millisecond), p50.Round(time.Millisecond), p99.Round(time.Millisecond))
}
