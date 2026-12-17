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

type result struct {
	mu       sync.Mutex
	status   map[int]int
	byNode   map[string]int
	overload map[string]int
}

func (r *result) add(status int, body string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status[status]++
	if status == 200 {
		fields := strings.Fields(body)
		if len(fields) > 0 {
			r.byNode[fields[0]]++
		}
	} else if strings.HasPrefix(body, "overloaded") {
		fields := strings.Fields(body)
		for _, f := range fields {
			if strings.HasPrefix(f, "node=") {
				r.overload[f]++
			}
		}
	}
}

func main() {
	url := flag.String("url", "http://127.0.0.1:18173/", "nginx 入口地址")
	qps := flag.Int("qps", 150, "每轮（1 秒内）发送多少个请求")
	secs := flag.Int("secs", 6, "打多少轮")
	flag.Parse()

	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        256,
			MaxIdleConnsPerHost: 256,
			IdleConnTimeout:     30 * time.Second,
		},
	}
	res := &result{status: map[int]int{}, byNode: map[string]int{}, overload: map[string]int{}}
	// 每轮在一个 1 秒窗口内打入 qps 个请求；轮间等 1.1 秒，让后端「最近 1 秒」的窗口清零。
	for round := 0; round < *secs; round++ {
		var wg sync.WaitGroup
		for i := 0; i < *qps; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, err := client.Get(*url)
				if err != nil {
					res.add(-1, err.Error())
					return
				}
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				res.add(resp.StatusCode, strings.TrimSpace(string(b)))
			}()
		}
		wg.Wait()
		if round < *secs-1 {
			time.Sleep(1100 * time.Millisecond)
		}
	}

	fmt.Printf("发送 %d 个请求（每秒 %d 个 × %d 轮，轮间冷却 1.1s）\n", *qps**secs, *qps, *secs)
	keys := make([]int, 0, len(res.status))
	for k := range res.status {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	fmt.Print("状态码：")
	for _, k := range keys {
		fmt.Printf("%d=%d  ", k, res.status[k])
	}
	fmt.Println()
	names := make([]string, 0, len(res.byNode))
	for n := range res.byNode {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("200 分担节点数：%d\n", len(names))
	for _, n := range names {
		fmt.Printf("  %-24s %d\n", n, res.byNode[n])
	}
	on := make([]string, 0, len(res.overload))
	for n := range res.overload {
		on = append(on, n)
	}
	sort.Strings(on)
	for _, n := range on {
		fmt.Printf("溢出节点 %-20s %d\n", n, res.overload[n])
	}
}