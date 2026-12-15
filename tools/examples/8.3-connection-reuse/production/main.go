package main

import (
	"flag"
	"fmt"
	"io"
	"bufio"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

var newConns atomic.Int64

func main() {
	mode := flag.String("mode", "server", "server | short-seq | pool | bad-pool")
	addr := flag.String("addr", "127.0.0.2:18080", "listen address for server")
	url := flag.String("url", "http://127.0.0.2:18080", "target URL for client")
	total := flag.Int("total", 500, "request count")
	conc := flag.Int("conc", 32, "concurrency")
	waves := flag.Int("waves", 0, "burst waves; 0 means one continuous batch")
	flag.Parse()

	switch *mode {
	case "server":
		serve(*addr)
	case "short-seq":
		shortSeq(*mode, *url, *total)
	case "pool":
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConns = *conc
		tr.MaxIdleConnsPerHost = *conc
		tr.MaxConnsPerHost = *conc
		tr.IdleConnTimeout = 50 * time.Second
		clientRun(*mode, *url, *total, *conc, *waves, tr)
	case "bad-pool":
		tr := http.DefaultTransport.(*http.Transport).Clone()
		clientRun(*mode, *url, *total, *conc, *waves, tr)
	case "pool-burst":
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConns = *conc
		tr.MaxIdleConnsPerHost = *conc
		tr.MaxConnsPerHost = *conc
		tr.IdleConnTimeout = 50 * time.Second
		clientRun(*mode, *url, *total, *conc, *waves, tr)
	default:
		fmt.Fprintf(os.Stderr, "unknown mode: %s\n", *mode)
		os.Exit(2)
	}
}

func serve(addr string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		panic(err)
	}
	fmt.Printf("listening %s\n", ln.Addr())
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(make([]byte, 2048))
		}),
		ConnState: func(c net.Conn, s http.ConnState) {
			if s == http.StateNew {
				fmt.Printf("NEW %d\n", newConns.Add(1))
			}
		},
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		panic(err)
	}
}

func shortSeq(mode, url string, total int) {
	u, err := neturl.Parse(url)
	if err != nil {
		panic(err)
	}
	start := time.Now()
	firstErr := ""
	for i := 1; i <= total; i++ {
		conn, err := net.DialTimeout("tcp", u.Host, time.Second)
		if err != nil {
			firstErr = fmt.Sprintf("第 %d 次请求失败：%v", i, err)
			break
		}
		_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: "+u.Host+"\r\n\r\n")
		br := bufio.NewReader(conn)
		if _, err = br.ReadString('\n'); err != nil {
			firstErr = fmt.Sprintf("第 %d 次读状态行失败：%v", i, err)
			_ = conn.Close()
			break
		}
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				firstErr = fmt.Sprintf("第 %d 次读响应头失败：%v", i, err)
				break
			}
			if line == "\r\n" {
				break
			}
		}
		if firstErr == "" {
			if _, err = io.ReadFull(br, make([]byte, 2048)); err != nil {
				firstErr = fmt.Sprintf("第 %d 次读响应体失败：%v", i, err)
			}
		}
		_ = conn.Close()
		if firstErr != "" {
			break
		}
		if i%25 == 0 {
			fmt.Printf("progress %d/%d\n", i, total)
		}
	}
	fails := 0
	if firstErr != "" {
		fails = 1
	}
	fmt.Printf("mode=%s total=%d conc=1 fail=%d first_error=%q elapsed=%v\n",
		mode, total, fails, firstErr, time.Since(start).Round(time.Millisecond))
	if fails > 0 {
		os.Exit(1)
	}
}

func clientRun(mode, url string, total, conc, waves int, tr *http.Transport) {
	start := time.Now()
	var fails int64
	var mu sync.Mutex
	firstErr := ""

	one := func() error {
		resp, err := (&http.Client{Transport: tr}).Get(url)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.Body.Close()
	}

	record := func(err error, i int) {
		atomic.AddInt64(&fails, 1)
		mu.Lock()
		if firstErr == "" {
			firstErr = fmt.Sprintf("第 %d 次请求失败：%v", i, err)
		}
		mu.Unlock()
	}

	batch := func(lo, hi int) {
		ch := make(chan int, hi-lo+1)
		for i := lo; i <= hi; i++ {
			ch <- i
		}
		close(ch)
		var wg sync.WaitGroup
		n := conc
		if hi-lo+1 < n {
			n = hi - lo + 1
		}
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for id := range ch {
					if err := one(); err != nil {
						record(err, id)
						return
					}
				}
			}()
		}
		wg.Wait()
	}

	if waves <= 0 {
		batch(1, total)
	} else {
		per := (total + waves - 1) / waves
		for w := 0; w < waves; w++ {
			lo := w*per + 1
			hi := lo + per - 1
			if hi > total {
				hi = total
			}
			batch(lo, hi)
			if w < waves-1 {
				time.Sleep(80 * time.Millisecond)
			}
		}
	}

	fmt.Printf("mode=%s total=%d conc=%d waves=%d fail=%d first_error=%q elapsed=%v\n",
		mode, total, conc, waves, atomic.LoadInt64(&fails), firstErr, time.Since(start).Round(time.Millisecond))
	if atomic.LoadInt64(&fails) > 0 {
		os.Exit(1)
	}
}
