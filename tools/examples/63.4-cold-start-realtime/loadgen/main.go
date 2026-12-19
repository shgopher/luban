// loadgen 用固定数量的 goroutine 同时打两个推荐实例，统计 explore / exploit 次数。
// 用法：loadgen -urls http://127.0.0.1:18081,http://127.0.0.1:18082 -cands r6,r11 -rounds 10 -c 200
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

func main() {
	urls := flag.String("urls", "http://127.0.0.1:18081,http://127.0.0.1:18082", "comma separated base urls")
	cands := flag.String("cands", "r6,r11,r26,r34,r39,r41,r44,r69,r75,r88,r93,r96,r102,r105,r119,r121,r131,r140,r150,r166,r178,r180", "comma separated request ids that pass the epsilon roll")
	rounds := flag.Int("rounds", 10, "how many times to repeat the candidate list")
	conc := flag.Int("c", 200, "concurrent workers")
	flag.Parse()

	var rids []string
	for _, c := range strings.Split(*cands, ",") {
		rids = append(rids, strings.TrimSpace(c))
	}
	var jobs []string
	for k := 0; k < *rounds; k++ {
		jobs = append(jobs, rids...)
	}
	baseUrls := strings.Split(*urls, ",")

	var explore, exploit, failed, idx atomic.Int64
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *conc}}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for w := 0; w < *conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				i := idx.Add(1) - 1
				if int(i) >= len(jobs) {
					return
				}
				base := strings.TrimSuffix(baseUrls[int(i)%len(baseUrls)], "/")
				resp, err := client.Get(fmt.Sprintf("%s/recommend?user=u1&rid=%s", base, jobs[i]))
				if err != nil {
					failed.Add(1)
					continue
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				switch {
				case strings.Contains(string(body), `"mode":"explore"`):
					explore.Add(1)
				case strings.Contains(string(body), `"mode":"exploit"`):
					exploit.Add(1)
				default:
					failed.Add(1)
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	fmt.Printf("requests=%d explore=%d exploit=%d failed=%d\n",
		len(jobs), explore.Load(), exploit.Load(), failed.Load())
}
