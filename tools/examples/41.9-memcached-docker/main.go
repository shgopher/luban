package main

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// 简单压测：50 个 goroutine，每连接用 50 条一组的流水线（与 redis-benchmark 默认
// pipeline=50 同口径），先 SET 后 GET，统计 GET 吞吐与分位数。

const (
	addr      = "127.0.0.1:11211"
	workers   = 50
	pipeline  = 50
	batches   = 40 // batches * workers * pipeline = 100000 条
)

func readReply(r *bufio.Reader, isGet bool, n int) {
	for i := 0; i < n; i++ {
		for {
			line, err := r.ReadString('\n')
			if err != nil || line == "\r\n" {
				return
			}
			if isGet && strings.HasPrefix(line, "VALUE") {
				r.ReadString('\n') // value 本体
				continue
			}
			if strings.HasPrefix(line, "END") || strings.HasPrefix(line, "STORED") {
				break
			}
		}
	}
}

func main() {
	var mu sync.Mutex
	var lat []time.Duration
	var errs int
	var wg sync.WaitGroup
	t0 := time.Now()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			c, err := net.Dial("tcp", addr)
			if err != nil {
				mu.Lock()
				errs++
				mu.Unlock()
				return
			}
			defer c.Close()
			r := bufio.NewReader(c)
			for b := 0; b < batches; b++ {
				var setBuf bytes.Buffer
				for i := 0; i < pipeline; i++ {
					k := b*pipeline + i
					v := fmt.Sprintf("v-%d-%d-%s", id, k, strings.Repeat("x", 24))
					fmt.Fprintf(&setBuf, "set k:%d:%d 0 60 %d\r\n%s\r\n", id, k, len(v), v)
				}
				c.Write(setBuf.Bytes())
				readReply(r, false, pipeline)
			}
			for b := 0; b < batches; b++ {
				var getBuf bytes.Buffer
				for i := 0; i < pipeline; i++ {
					k := b*pipeline + i
					fmt.Fprintf(&getBuf, "get k:%d:%d\r\n", id, k)
				}
				s := time.Now()
				c.Write(getBuf.Bytes())
				readReply(r, true, pipeline)
				d := time.Since(s)
				mu.Lock()
				lat = append(lat, d)
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	total := workers * batches * pipeline
	dur := time.Since(t0)
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	fmt.Printf("GET %d 次（%d 并发 × pipeline %d），吞吐 %.0f QPS，单批 p50 = %v，连接失败 %d\n",
		total, workers, pipeline, float64(total)/dur.Seconds(), lat[len(lat)/2], errs)
}
