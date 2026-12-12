// 最小拉式监控：一个进程演三个角色。
// 角色 1：被监控程序 —— /metrics 暴露一行纯文本（Prometheus 抓的就是这种格式）。
// 角色 2：抓取器 —— 每秒主动 GET 一次 /metrics，把 (时间, 值) 存进内存切片。
// 角色 3：查询 —— 用切片里的首尾两个样本算 rate（每秒增量）。
//
// 运行：go run main.go   然后另开终端 curl 127.0.0.1:9091/hit 几次。
package main

import (
	"bufio"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	mu      sync.Mutex
	counter int64 // demo_requests_total：/hit 每敲一次加一
)

// role1：被监控程序。/metrics 输出的是「 exposition 纯文本」：名字 + 值，一行一条。
func metricsHandler(w http.ResponseWriter, _ *http.Request) {
	mu.Lock()
	v := counter
	mu.Unlock()
	fmt.Fprintf(w, "demo_requests_total %d\n", v)
}

// /hit 模拟业务流量。
func hitHandler(w http.ResponseWriter, _ *http.Request) {
	mu.Lock()
	counter++
	mu.Unlock()
	fmt.Fprintln(w, "ok")
}

func main() {
	http.HandleFunc("/metrics", metricsHandler)
	http.HandleFunc("/hit", hitHandler)

	// role2+3：抓取器 + 查询。真实 Prometheus 把样本存进 TSDB，这里用内存切片代替。
	type sample struct {
		t time.Time
		v int64
	}
	series := []sample{}
	go func() {
		for range time.Tick(time.Second) { // 抓取间隔：真实默认 15s，这里 1s 便于观察
			resp, err := http.Get("http://127.0.0.1:9091/metrics")
			if err != nil {
				continue // 目标挂了就跳过这一轮，对应真实场景的 up==0
			}
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line := sc.Text()
				if !strings.HasPrefix(line, "demo_requests_total ") {
					continue
				}
				var v int64
				fmt.Sscanf(line, "demo_requests_total %d", &v)
				series = append(series, sample{t: time.Now(), v: v})
			}
			resp.Body.Close()
			if len(series) >= 2 {
				first, last := series[0], series[len(series)-1]
				secs := last.t.Sub(first.t).Seconds()
				rate := float64(last.v-first.v) / secs // rate = Δ值 / Δ时间
				fmt.Printf("样本数=%d 最新值=%d rate=%.2f/s\n", len(series), last.v, rate)
			}
		}
	}()
	log.Fatal(http.ListenAndServe(":9091", nil))
}
