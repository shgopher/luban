// 五十来行的反向代理：一次转发只做四件事——收请求、改写头、连上游、回传响应。
// 它不做连接池、不做重试、不做缓冲，慢得不能上线；但它把「代理到底改了什么」摊在纸面上。
//
//	go run . -listen :8080 -upstream 127.0.0.1:9001
package main

import (
	"bufio"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

func main() {
	listen := flag.String("listen", ":8080", "代理监听地址")
	upstream := flag.String("upstream", "127.0.0.1:9001", "上游地址")
	flag.Parse()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ① 连上游。真实代理在这一步查连接池；连不上就是 502
		conn, err := net.Dial("tcp", *upstream)
		if err != nil {
			http.Error(w, "upstream unreachable", http.StatusBadGateway)
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)

		// ② 写请求行 + 请求头：删 hop-by-hop，补 Host，追加 XFF
		var b strings.Builder
		b.WriteString(r.Method + " " + r.URL.RequestURI() + " HTTP/1.1\r\n")
		b.WriteString("Host: " + r.Host + "\r\n") // Go 把 Host 从 Header 提到了 r.Host，不补就是 400
		if r.ContentLength > 0 {
			b.WriteString("Content-Length: " + strconv.FormatInt(r.ContentLength, 10) + "\r\n")
		}
		for k, vs := range r.Header {
			if isHopByHop(k) || k == "Host" || k == "Content-Length" ||
				textproto.CanonicalMIMEHeaderKey(k) == "X-Forwarded-For" {
				continue
			}
			for _, v := range vs {
				b.WriteString(k + ": " + v + "\r\n")
			}
		}
		xff := r.Header.Get("X-Forwarded-For")
		if xff != "" {
			xff += ", " // 已有一串：追加，不覆盖
		}
		b.WriteString("X-Forwarded-For: " + xff + clientIP(r) + "\r\n")
		b.WriteString("Connection: close\r\n\r\n")
		if _, err := io.WriteString(conn, b.String()); err != nil {
			http.Error(w, "write failed", http.StatusBadGateway)
			return
		}
		if r.Body != nil {
			io.Copy(conn, r.Body) // 请求体原样搬过去
		}

		// ③ 读上游响应头，回写状态码与头
		resp, err := http.ReadResponse(br, r)
		if err != nil {
			http.Error(w, "bad upstream response", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, vs := range resp.Header {
			if isHopByHop(k) {
				continue
			}
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)

		// ④ 边读边写、每块立刻 flush——SSE 能不能实时到达就看这一句
		buf := make([]byte, 8192)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				w.Write(buf[:n])
				w.(http.Flusher).Flush()
			}
			if err != nil {
				break
			}
		}
	})

	log.Printf("proxy %s -> %s", *listen, *upstream)
	log.Fatal(http.ListenAndServe(*listen, handler))
}

func isHopByHop(h string) bool {
	switch textproto.CanonicalMIMEHeaderKey(h) {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	}
	return false
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
