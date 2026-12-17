// 生产版压测客户端：按固定间隔请求 nginx，统计状态码与响应里的实例名。
//   -url http://127.0.0.1:35791/work?ms=20 -every 50ms -duration 4200ms
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:35791/work?ms=20", "目标 URL")
	every := flag.Duration("every", 50*time.Millisecond, "请求间隔")
	duration := flag.Duration("duration", 4200*time.Millisecond, "总时长")
	flag.Parse()

	client := &http.Client{Timeout: 3 * time.Second}
	var mu sync.Mutex
	status := map[string]int{}
	instances := map[string]int{}
	total := 0
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; ; i++ {
		at := time.Duration(i) * *every
		if at >= *duration {
			break
		}
		wg.Add(1)
		go func(at time.Duration) {
			defer wg.Done()
			time.Sleep(time.Until(start.Add(at)))
			code := "ERR"
			body := ""
			resp, err := client.Get(*url)
			if err == nil {
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				code = fmt.Sprintf("%d", resp.StatusCode)
				body = strings.TrimSpace(string(b))
			}
			inst := "-"
			if k := strings.Index(body, "instance="); k >= 0 {
				inst = strings.Fields(body[k+len("instance="):])[0]
			}
			mu.Lock()
			defer mu.Unlock()
			total++
			status[code]++
			if code == "200" {
				instances[inst]++
			}
		}(at)
	}
	wg.Wait()
	keys := make([]string, 0, len(status))
	for k := range status {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("压测：%s × 每 %s，共 %s，发出 %d 个请求\n", *url, *every, *duration, total)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, status[k]))
	}
	fmt.Printf("状态：%s\n", strings.Join(parts, "  "))
	oks := 0
	ik := make([]string, 0, len(instances))
	for k, v := range instances {
		ok := k
		ik = append(ik, fmt.Sprintf("%s=%d", ok, v))
		oks += v
	}
	sort.Strings(ik)
	fmt.Printf("200 响应来自实例：%s（失败 %d，失败率 %.1f%%）\n", strings.Join(ik, "  "), total-oks, 100*float64(total-oks)/float64(total))
}
