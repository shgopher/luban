// 47.8 的压测器：两种模式。
//
//	-mode req  ：固定并发打 QPS，报 P50 / P99
//	-mode conn ：只建连接、每个连接发一次请求，看网关能同时挂住多少条
//
// 用它是因为网关的容量有两个完全不同的上限：QPS 上限（CPU 先到顶）和连接数上限（fd / 内存先到顶）。
// 一个数字测不出来。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:10000/api/ok", "目标地址")
	conc := flag.Int("c", 8, "并发数（-mode req）")
	dur := flag.Duration("d", 10*time.Second, "压测时长（-mode req）")
	mode := flag.String("mode", "req", "req 打 QPS，conn 建连接")
	nconn := flag.Int("n", 1000, "要建立的连接数（-mode conn）")
	host := flag.String("host", "127.0.0.1:10000", "host:port（-mode conn）")
	path := flag.String("path", "/api/ok", "请求路径（-mode conn）")
	flag.Parse()

	if *mode == "conn" {
		measureConns(*host, *path, *nconn)
		return
	}
	measureQPS(*url, *conc, *dur)
}

func measureQPS(url string, conc int, dur time.Duration) {
	tr := &http.Transport{
		MaxIdleConns:        conc * 4,
		MaxIdleConnsPerHost: conc * 4,
		MaxConnsPerHost:     conc * 4,
		DisableKeepAlives:   false,
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}

	var ok, failed int64
	var mu sync.Mutex
	var lat []time.Duration
	deadline := time.Now().Add(dur)

	var wg sync.WaitGroup
	for i := 0; i < conc; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]time.Duration, 0, 4096)
			for time.Now().Before(deadline) {
				t0 := time.Now()
				resp, err := client.Get(url)
				if err != nil {
					atomic.AddInt64(&failed, 1)
					continue
				}
				_, _ = bufio.NewReader(resp.Body).ReadString('\n')
				resp.Body.Close()
				if resp.StatusCode == 200 {
					atomic.AddInt64(&ok, 1)
					local = append(local, time.Since(t0))
				} else {
					atomic.AddInt64(&failed, 1)
				}
			}
			mu.Lock()
			lat = append(lat, local...)
			mu.Unlock()
		}()
	}
	wg.Wait()

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	total := int64(len(lat)) + atomic.LoadInt64(&failed)
	qps := float64(atomic.LoadInt64(&ok)) / dur.Seconds()
	p := func(q float64) time.Duration {
		if len(lat) == 0 {
			return 0
		}
		return lat[int(float64(len(lat)-1)*q)]
	}
	fmt.Printf("并发 %d，%s：QPS %d，P50 %s，P99 %s，成功 %d，失败 %d（总 %d）\n",
		conc, dur, int(qps), ms(p(0.5)), ms(p(0.99)),
		atomic.LoadInt64(&ok), atomic.LoadInt64(&failed), total)
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000)
}

// measureConns 顺序建连：建一条、发一个请求、读掉响应，然后不清：这条连接继续挂着。
// 一旦建连失败就停，同时报出「在第几条失败」和错误原文。
func measureConns(host, path string, n int) {
	conns := make([]net.Conn, 0, n)
	var firstErr string
	opened, consecFail := 0, 0
	// fd 满了以后 Envoy 无法 accept，listen backlog 会满，新连接不是被 RST 而是握手超时。
	// 所以超时给短一点（500ms），连续 3 条失败就停，否则一轮要等几分钟。
	for i := 0; i < n; i++ {
		c, err := net.DialTimeout("tcp", host, 500*time.Millisecond)
		if err != nil {
			consecFail++
			firstErr = err.Error()
			if consecFail >= 3 {
				break
			}
			continue
		}
		consecFail = 0
		fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: keep-alive\r\n\r\n", path, host)
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		br := bufio.NewReader(c)
		resp, err := http.ReadResponse(br, nil)
		if err != nil {
			firstErr = err.Error()
			c.Close()
			break
		}
		_, _ = br.ReadString('\n')
		resp.Body.Close()
		_ = c.SetReadDeadline(time.Time{})
		conns = append(conns, c)
		opened++
	}
	fmt.Printf("尝试建 %d 条连接，成功 %d 条\n", n, opened)
	if firstErr != "" {
		fmt.Printf("第 %d 条开始失败：%s\n", opened+1, firstErr)
	}
	for _, c := range conns {
		c.Close()
	}
}
