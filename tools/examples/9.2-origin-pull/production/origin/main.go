// 最小源站：每次 /asset.js 都打一行 ORIGIN 日志，方便用 docker logs 数回源次数。
package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

var hits atomic.Int64
var down atomic.Bool

func main() {
	delayMS, _ := strconv.Atoi(os.Getenv("DELAY_MS")) // 放大并发窗口，让“合并 vs 不合并”的数字稳定
	http.HandleFunc("/asset.js", func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if down.Load() {
			fmt.Printf("ORIGIN %d 503 %s\n", n, r.URL.Path)
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "origin down\n")
			return
		}
		fmt.Printf("ORIGIN %d 200 %s\n", n, r.URL.Path)
		time.Sleep(time.Duration(delayMS) * time.Millisecond)
		w.Header().Set("Content-Type", "application/javascript")
		fmt.Fprint(w, "window.assetVersion = \"v1\";\n")
	})
	http.HandleFunc("/__toggle", func(w http.ResponseWriter, r *http.Request) {
		down.Store(r.URL.Query().Get("fail") == "1")
		fmt.Fprintf(w, "fail=%v count=%d\n", down.Load(), hits.Load())
	})
	http.HandleFunc("/__count", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%d\n", hits.Load())
	})
	fmt.Println("origin ready on 127.0.0.1:18080")
	if err := http.ListenAndServe("127.0.0.1:18080", nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
