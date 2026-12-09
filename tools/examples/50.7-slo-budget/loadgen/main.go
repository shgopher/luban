// 50.7 SLO 与错误预算：最简压测器。
//
// 燃烧率是「错误率 ÷ 允许错误率」，没有流量就没有错误率；
// 所以实验必须先把分母打起来：-rps 200 表示每秒 200 个真实业务请求。
// -healthz 用来单独灌健康检查流量，演示「分母被探针稀释」这条失败路径。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func burn(client *http.Client, url string, rps int, dur time.Duration, ok, fail *int64) {
	var wg sync.WaitGroup
	deadline := time.Now().Add(dur)
	for i := 0; i < rps; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for time.Now().Before(deadline) {
				<-t.C
				resp, err := client.Get(url)
				if err != nil || resp.StatusCode >= 500 {
					atomic.AddInt64(fail, 1)
				} else {
					atomic.AddInt64(ok, 1)
				}
				if resp != nil {
					resp.Body.Close()
				}
			}
		}()
	}
	wg.Wait()
}

func main() {
	base := flag.String("base", "http://127.0.0.1:9200", "目标地址")
	rps := flag.Int("rps", 200, "每秒业务请求数")
	healthz := flag.Int("healthz", 0, "每秒健康检查请求数，用来演示分母稀释")
	dur := flag.Duration("dur", 12*time.Minute, "持续时间")
	flag.Parse()

	client := &http.Client{Timeout: 3 * time.Second}
	var ok, fail, hok int64
	var hfail int64

	if *healthz > 0 {
		go burn(client, *base+"/healthz", *healthz, *dur, &hok, &hfail)
	}
	burn(client, *base+"/checkout", *rps, *dur, &ok, &fail)

	fmt.Printf("checkout ok=%d fail=%d | healthz ok=%d fail=%d\n", ok, fail, hok, hfail)
}
