// 原理版：用httptest统计100个并发请求实际新建的连接数。
// 输入固定，输出只看连接数与协议，不打印随机器而漂的耗时。
package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
)

const requests = 100

type countingListener struct {
	net.Listener
	conns int64
	bytes int64
}

type countingConn struct {
	net.Conn
	n *int64
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	atomic.AddInt64(c.n, int64(n))
	return n, err
}

func (l *countingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	atomic.AddInt64(&l.conns, 1)
	return &countingConn{Conn: c, n: &l.bytes}, nil
}

func run(forceH2 bool, url, cookie string) (int64, string) {
	tr := &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // 本地自签证书
		ForceAttemptHTTP2: forceH2,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	// 预热：先建好连接，避免100个请求同时抢建连掩盖协议差异。
	req, _ := http.NewRequest("GET", url+"/warmup", nil)
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	var wg sync.WaitGroup
	proto := ""
	var mu sync.Mutex
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, _ := http.NewRequest("GET", url+"/api", nil)
			if cookie != "" {
				r.Header.Set("Cookie", cookie)
			}
			resp, err := client.Do(r)
			if err != nil {
				panic(err)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			mu.Lock()
			proto = resp.Proto
			mu.Unlock()
		}()
	}
	wg.Wait()
	return 0, proto
}

func main() {
	log.SetOutput(io.Discard) // 关闭连接时的TLS告警与本例结论无关，避免污染回显
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = true
	cl := &countingListener{Listener: srv.Listener}
	srv.Listener = cl
	srv.StartTLS()
	defer srv.Close()

	for _, tc := range []struct{ name, cookie string }{
		{"无 Cookie", ""},
		{"500B Cookie", "session=" + strings.Repeat("b", 492)},
		{"4KB Cookie", "session=" + strings.Repeat("a", 4000)},
	} {
		fmt.Printf("== %s ==\n", tc.name)
		for _, h2 := range []bool{false, true} {
			start := atomic.LoadInt64(&cl.conns)
			startBytes := atomic.LoadInt64(&cl.bytes)
			_, proto := run(h2, srv.URL, tc.cookie)
			delta := atomic.LoadInt64(&cl.conns) - start
			bytes := atomic.LoadInt64(&cl.bytes) - startBytes
			fmt.Printf("  %-8s 协议 %-8s 新建连接 %3d  服务端收到 %6.1f KB\n",
				map[bool]string{false: "HTTP/1.1", true: "HTTP/2"}[h2], proto, delta, float64(bytes)/1024)
			srv.CloseClientConnections()
		}
	}
}
