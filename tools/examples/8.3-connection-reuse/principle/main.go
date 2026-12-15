package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	var newConns atomic.Int64
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(make([]byte, 2048))
		}),
		ConnState: func(c net.Conn, s http.ConnState) {
			if s == http.StateNew {
				newConns.Add(1)
			}
		},
	}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	url := "http://" + ln.Addr().String()
	const total, conc = 500, 32
	fmt.Printf("输入：%d 个请求，%d 并发，响应 2048 字节\n", total, conc)
	fmt.Printf("手算：短连接新建 %d 条；池上限 %d，新建不应超过 %d 条\n", total, conc, conc)

	newConns.Store(0)
	start := time.Now()
	run(url, total, conc, func() *http.Client {
		return &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	})
	short, shortConns := time.Since(start), newConns.Load()

	newConns.Store(0)
	tr := &http.Transport{
		MaxIdleConns:        conc,
		MaxIdleConnsPerHost: conc,
		MaxConnsPerHost:     conc,
		IdleConnTimeout:     30 * time.Second,
	}
	start = time.Now()
	run(url, total, conc, func() *http.Client { return &http.Client{Transport: tr} })
	keep, keepConns := time.Since(start), newConns.Load()

	fmt.Printf("短连接：新建 %d 条，耗时 %v\n", shortConns, short.Round(time.Millisecond))
	fmt.Printf("连接池：新建 %d 条，耗时 %v\n", keepConns, keep.Round(time.Millisecond))
}

func run(url string, total, conc int, newClient func() *http.Client) {
	ch := make(chan struct{}, total)
	for i := 0; i < total; i++ {
		ch <- struct{}{}
	}
	close(ch)

	var wg sync.WaitGroup
	for i := 0; i < conc; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := newClient()
			for range ch {
				resp, err := c.Get(url)
				if err != nil {
					panic(err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
}
