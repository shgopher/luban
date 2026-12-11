// 上游服务：只做一件事——把「这条请求来自哪条连接、是这条连接上的第几次复用」打出来。
// 代理到上游的长连接有没有真的生效，只能靠这个数字判断。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

type ctxKey struct{}

// 一条 TCP 连接的身份：编号 + 已经服务过几个请求
type connCounter struct {
	id   int64
	seq  int64
	seen time.Time
}

var nextConnID atomic.Int64

func main() {
	addr := flag.String("addr", ":9001", "监听地址")
	idle := flag.Duration("idle", 60*time.Second, "keep-alive 空闲多久后由上游主动关闭")
	slow := flag.Duration("slow", 3*time.Second, "/api/slow 的耗时")
	flag.Parse()

	mux := http.NewServeMux()

	// 回显：让读者看到代理到底改写了哪些头
	mux.HandleFunc("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Context().Value(ctxKey{}).(*connCounter)
		out := map[string]any{
			"conn":        c.id,
			"seq":         atomic.AddInt64(&c.seq, 1), // 第几次复用这条连接
			"method":      r.Method,
			"host":        r.Host,
			"remote":      r.RemoteAddr,
			"xff":         r.Header.Get("X-Forwarded-For"),
			"x_real_ip":   r.Header.Get("X-Real-Ip"),
			"proto":       r.Header.Get("X-Forwarded-Proto"),
			"req_id":      r.Header.Get("X-Request-Id"),
			"connection":  r.Header.Get("Connection"),
			"te":          r.Header.Get("Te"),
			"u_backend":   "upstream-9001",
			"upstream_ip": localIP(),
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})

	// 慢接口：用来打 proxy_read_timeout
	mux.HandleFunc("/api/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(*slow)
		fmt.Fprintf(w, "slow done after %s\n", *slow)
	})

	// 流式接口：每 200ms 一条事件，共 5 条，用来验证缓冲开关。
	// 挂两个路径是为了对照：/api/streambuf 命中 /api/（缓冲开），
	// /api/stream/sse 命中 /api/stream/（缓冲关）。
	stream := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		for i := 1; i <= 5; i++ {
			fmt.Fprintf(w, "event: tick\ndata: %d %s\n\n", i, time.Now().Format("15:04:05.000"))
			if fl != nil {
				fl.Flush()
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	mux.HandleFunc("/api/stream", stream)
	mux.HandleFunc("/api/streambuf", stream)
	mux.HandleFunc("/api/stream/sse", stream)

	// 上传：用来打 client_max_body_size
	mux.HandleFunc("/api/upload", func(w http.ResponseWriter, r *http.Request) {
		n, _ := r.Body.Read(make([]byte, 1))
		fmt.Fprintf(w, "accepted, first byte read=%d\n", n)
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		IdleTimeout:       *idle, // 空闲连接由上游先关，这才是真实世界的默认
		ReadHeaderTimeout: 5 * time.Second,
		// 每条新连接进来时挂一个计数器，ConnState 里能看出连接何时断开
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, ctxKey{}, &connCounter{id: nextConnID.Add(1), seen: time.Now()})
		},
	}
	log.Printf("upstream listening on %s, idle timeout %s", *addr, *idle)
	log.Fatal(srv.ListenAndServe())
}

func localIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return "unknown"
}
