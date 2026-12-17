// 原理版：真实 net/http 请求，走一遍“假设 → 注入 → 采样 → 中止”。
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"
)

func main() {
	var n atomic.Int32
	injecting := atomic.Bool{}
	injecting.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := n.Add(1)
		// 计划在第 3–6 个请求注入：第 5 个返回 500，第 3、4、6 个各加 50ms。
		if injecting.Load() && i >= 3 && i <= 6 {
			if i == 5 {
				http.Error(w, "injected error", http.StatusInternalServerError)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	fmt.Println("假设：注入期间错误率 ≤ 10%；中止线：20%")
	client := &http.Client{Timeout: time.Second}
	injected, failed, aborted := 0, 0, false
	peak := 0.0
	for i := 1; i <= 8; i++ {
		start := time.Now()
		resp, err := client.Get(srv.URL)
		cost := time.Since(start)
		status := 0
		if err == nil {
			status = resp.StatusCode
			resp.Body.Close()
		}
		if injecting.Load() && i >= 3 && i <= 6 {
			injected++
			if status != http.StatusOK {
				failed++
			}
			if rate := float64(failed) / float64(injected); rate > peak {
				peak = rate
			}
		}
		fmt.Printf("#%d HTTP %d %.1fms\n", i, status, float64(cost.Microseconds())/1000)
		// 注入后的错误率一过 20% 就立刻停止注入，后面的请求不再受影响。
		if injecting.Load() && injected > 0 && float64(failed)/float64(injected) > 0.20 {
			injecting.Store(false)
			aborted = true
			fmt.Printf("中止：注入 %d 个请求，失败 %d 个（%.1f%% > 20%%）\n",
				injected, failed, 100*float64(failed)/float64(injected))
		}
	}
	switch {
	case aborted:
		fmt.Println("结论：假设未验证（实验被中止，不能算通过）")
	case peak > 0.10:
		fmt.Println("结论：假设不成立（峰值错误率超过 10%）")
	default:
		fmt.Println("结论：假设成立（注入期间错误率始终 ≤ 10%）")
	}
}
