package main

import (
	"flag"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"runtime/metrics"
	"strconv"
)

var sink any

//go:noinline
func slow(n int) {
	for i := 0; i < n; i++ {
		sink = fmt.Sprintf("user-%d:%d", i, i*2)
	}
}

//go:noinline
func fast(n int) {
	buf := make([]byte, 0, 32)
	for i := 0; i < n; i++ {
		buf = buf[:0]
		buf = append(buf, "user-"...)
		buf = strconv.AppendInt(buf, int64(i), 10)
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, int64(i*2), 10)
		sink = string(buf)
	}
}

func allocBytes() uint64 {
	s := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	metrics.Read(s)
	return s[0].Value.Uint64()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "listen address")
	flag.Parse()
	http.HandleFunc("/alloc", func(w http.ResponseWriter, r *http.Request) {
		n := 2000
		if v := r.URL.Query().Get("n"); v != "" {
			if x, err := strconv.Atoi(v); err == nil && x > 0 && x < 20000 {
				n = x
			}
		}
		mode := r.URL.Query().Get("mode")
		before := allocBytes()
		if mode == "fast" {
			fast(n)
		} else {
			slow(n)
		}
		fmt.Fprintf(w, "mode=%s n=%d alloc_bytes_delta=%d\n", mode, n, allocBytes()-before)
	})
	http.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "/gc/heap/allocs:bytes=%d\n", allocBytes())
	})
	if err := http.ListenAndServe(*addr, nil); err != nil {
		panic(err)
	}
}
