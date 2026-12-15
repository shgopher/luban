// HTTP/3 客户端：用 quic-go 的 http3.RoundTripper 实际发起 h3 请求。
// 生产端由 Caddy 2.10.2 在 UDP 443 上提供 HTTP/3，这里只打印真实协商结果。
package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/quic-go/quic-go/http3"
)

func main() {
	url := "https://127.0.0.1:18443/"
	if len(os.Args) > 1 {
		url = os.Args[1]
	}
	rt := &http3.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // Caddy 本地内部CA，自签证书
	}
	defer rt.Close()
	client := &http.Client{Transport: rt, Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		fmt.Printf("new request error: %v\n", err)
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("h3 error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("h3 status=%s proto=%s body=%q\n", resp.Status, resp.Proto, string(body))
}
