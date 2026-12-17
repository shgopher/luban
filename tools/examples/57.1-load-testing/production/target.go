package main

import (
	"flag"
	"fmt"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	latency := flag.Duration("latency", 50*time.Millisecond, "每个请求的处理时间")
	slots := flag.Int("slots", 4, "同时处理的请求数")
	maxWait := flag.Duration("max-wait", 50*time.Millisecond, "排队最长等待时间")
	flag.Parse()

	sem := make(chan struct{}, *slots)
	http.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			time.Sleep(*latency)
			fmt.Fprintln(w, "ok")
		case <-time.After(*maxWait):
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, "busy")
		}
	})
	fmt.Printf("target listening %s latency=%s slots=%d maxWait=%s\n", *addr, *latency, *slots, *maxWait)
	http.ListenAndServe(*addr, nil)
}
