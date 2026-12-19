// bench 并发打 N 个推荐请求，统计 p50/p95/p99、降级率与错误数。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type resp struct {
	Items    []json.RawMessage `json:"items"`
	Degraded bool              `json:"degraded"`
	Reason   string            `json:"reason"`
}

func main() {
	url := flag.String("url", "http://luban631-rec:8080/recommend?uid=u1", "请求地址")
	n := flag.Int("n", 200, "总请求数")
	c := flag.Int("c", 4, "并发数")
	flag.Parse()

	lat := make([]float64, 0, *n)
	var mu sync.Mutex
	var wg sync.WaitGroup
	degraded, failed, minItems := 0, 0, 1<<30
	reasons := map[string]int{}
	jobs := make(chan int, *n)
	for i := 0; i < *n; i++ {
		jobs <- i
	}
	close(jobs)

	client := &http.Client{Timeout: 2 * time.Second}
	for w := 0; w < *c; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				start := time.Now()
				r, err := client.Get(*url)
				elapsed := float64(time.Since(start).Microseconds()) / 1000
				mu.Lock()
				lat = append(lat, elapsed)
				if err != nil {
					failed++
					mu.Unlock()
					continue
				}
				body, _ := io.ReadAll(r.Body)
				r.Body.Close()
				var out resp
				if r.StatusCode != http.StatusOK || json.Unmarshal(body, &out) != nil {
					failed++
				} else {
					if out.Degraded {
						degraded++
						reasons[out.Reason]++
					}
					if len(out.Items) < minItems {
						minItems = len(out.Items)
					}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	sort.Float64s(lat)
	pct := func(p float64) float64 {
		if len(lat) == 0 {
			return 0
		}
		i := int(p * float64(len(lat)-1))
		return lat[i]
	}
	fmt.Printf("requests=%d concurrency=%d status_ok=%d failed=%d degraded=%d (%.1f%%) items_min=%d\n",
		*n, *c, len(lat)-failed, failed, degraded, float64(degraded)*100/float64(*n), minItems)
	fmt.Printf("latency_ms p50=%.1f p95=%.1f p99=%.1f max=%.1f\n", pct(0.50), pct(0.95), pct(0.99), lat[len(lat)-1])
	if len(reasons) > 0 {
		fmt.Printf("degraded_reasons=")
		keys := make([]string, 0, len(reasons))
		for k := range reasons {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("%s:%d ", k, reasons[k])
		}
		fmt.Println()
	}
	if failed > 0 {
		os.Exit(1)
	}
}
