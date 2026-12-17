package main

import (
	"flag"
	"fmt"
	"net/http"
	"sync"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	name := flag.String("name", "node", "节点名，写进响应体")
	az := flag.String("az", "A", "所在可用区")
	limit := flag.Int("limit", 20, "最近 1 秒内最多处理的请求数，超过返回 503")
	flag.Parse()

	var mu sync.Mutex
	var stamps []time.Time // 最近 1 秒内已接收请求的时间戳，滑动窗口限流

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		mu.Lock()
		cut := now.Add(-time.Second)
		i := 0
		for i < len(stamps) && !stamps[i].After(cut) { // 丢掉 1 秒以前的记录
			i++
		}
		stamps = stamps[i:]
		ok := len(stamps) < *limit
		if ok {
			stamps = append(stamps, now)
		}
		mu.Unlock()
		if !ok { // 超过安全容量，模拟真实节点被打满
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, "overloaded node=%s az=%s\n", *name, *az)
			return
		}
		fmt.Fprintf(w, "node=%s az=%s\n", *name, *az)
	})
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	if err := http.ListenAndServe(*addr, nil); err != nil {
		panic(err)
	}
}