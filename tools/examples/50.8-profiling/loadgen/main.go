// loadgen：恒定并发打 /order，并可选地打 /admin/wait 制造等待。
//
// 用法：go run ./loadgen -url http://127.0.0.1:9500/order -conc 8 -secs 60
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
	url := flag.String("url", "http://127.0.0.1:9500/order", "target")
	conc := flag.Int("conc", 8, "concurrency")
	secs := flag.Int("secs", 60, "duration seconds")
	flag.Parse()

	client := &http.Client{Timeout: 10 * time.Second}
	var ok, fail atomic.Int64
	deadline := time.Now().Add(time.Duration(*secs) * time.Second)
	var wg sync.WaitGroup
	for i := 0; i < *conc; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				resp, err := client.Get(*url)
				if err != nil || resp.StatusCode != 200 {
					fail.Add(1)
					if resp != nil {
						resp.Body.Close()
					}
					time.Sleep(10 * time.Millisecond)
					continue
				}
				resp.Body.Close()
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	fmt.Printf("loadgen: ok=%d fail=%d in %ds\n", ok.Load(), fail.Load(), *secs)
}
