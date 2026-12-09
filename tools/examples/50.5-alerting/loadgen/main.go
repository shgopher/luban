// 50.5 告警：最简压测器。告警要有「流量」才有燃烧率，光有规则没有请求，
// 错误率的分母是 0，实验什么也看不到。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	base := flag.String("base", "http://127.0.0.1:9200", "目标实例")
	rps := flag.Int("rps", 40, "每秒请求数")
	dur := flag.Duration("dur", 10*time.Minute, "持续时间")
	route := flag.String("route", "/checkout", "请求路径")
	flag.Parse()

	var ok, fail int64
	client := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(*dur)
	var wg sync.WaitGroup

	for w := 0; w < *rps; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for time.Now().Before(deadline) {
				<-t.C
				resp, err := client.Get(*base + *route)
				if err != nil || resp.StatusCode >= 500 {
					atomic.AddInt64(&fail, 1)
				} else {
					atomic.AddInt64(&ok, 1)
				}
				if resp != nil {
					resp.Body.Close()
				}
			}
		}()
	}
	wg.Wait()
	fmt.Printf("%s ok=%d fail=%d\n", *base, ok, fail)
}
