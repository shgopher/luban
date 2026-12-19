// loadgen：向 /decide 发 N 个不同 uid 的请求，统计每个 variation 的请求数。
// go run ./cmd/loadgen -url http://127.0.0.1:38080 -n 20000
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:38080", "ab-service 地址")
	n := flag.Int("n", 20000, "请求总数")
	conc := flag.Int("concurrency", 50, "并发数")
	flag.Parse()

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 100,
			IdleConnTimeout:     30 * time.Second,
		},
	}
	var mu sync.Mutex
	counts := map[string]int{}
	var ok, fail atomic.Int64

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < *conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				uid := fmt.Sprintf("u%06d", i)
				resp, err := client.Get(*url + "/decide?uid=" + uid)
				if err != nil {
					fail.Add(1)
					continue
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				var r struct {
					Variation string `json:"variation"`
				}
				if json.Unmarshal(body, &r) != nil {
					fail.Add(1)
					continue
				}
				mu.Lock()
				counts[r.Variation]++
				mu.Unlock()
				ok.Add(1)
			}
		}()
	}
	for i := 0; i < *n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	fmt.Printf("requests=%d ok=%d fail=%d\n", *n, ok.Load(), fail.Load())
	for _, v := range []string{"control", "treatment", "baseline"} {
		if c, found := counts[v]; found {
			fmt.Printf("variation=%-10s count=%d\n", v, c)
		}
	}
}