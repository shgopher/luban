// 30.5 原理版：最小 sidecar。业务服务里没有超时/重试，治理全在代理里。
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"time"
)

func main() {
	var flakyCalls int32
	// 业务服务：/fast 正常，/slow 一直慢，/flaky 第一次慢。没有任何治理代码。
	biz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fast":
			fmt.Fprint(w, "fast-ok")
		case "/slow":
			time.Sleep(80 * time.Millisecond)
			fmt.Fprint(w, "slow-ok")
		case "/flaky":
			if atomic.AddInt32(&flakyCalls, 1) == 1 {
				time.Sleep(80 * time.Millisecond)
			}
			fmt.Fprint(w, "flaky-ok")
		default:
			http.NotFound(w, r)
		}
	}))
	defer biz.Close()
	target, _ := url.Parse(biz.URL)

	// sidecar：超时 50ms、最多 2 次尝试；客户端只访问它，业务服务感知不到。
	mesh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for i := 1; i <= 2; i++ {
			ctx, cancel := context.WithTimeout(r.Context(), 50*time.Millisecond)
			req, _ := http.NewRequestWithContext(ctx, r.Method, target.String()+r.URL.Path, nil)
			req.Header.Set("x-mesh-attempt", fmt.Sprint(i)) // 染色：下游能看到第几次尝试
			resp, err := http.DefaultClient.Do(req)
			if err == nil && resp.StatusCode < 500 {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				cancel()
				fmt.Printf("  [sidecar] 第 %d 次尝试 -> %d\n", i, resp.StatusCode)
				w.Write(body)
				return
			}
			if resp != nil {
				resp.Body.Close()
			}
			cancel()
			fmt.Printf("  [sidecar] 第 %d 次尝试 -> %v\n", i, err)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, "upstream unavailable (2 attempts timed out)")
	}))
	defer mesh.Close()

	fmt.Println("=== 客户端只访问 sidecar；业务进程里没有一行治理代码 ===")
	for _, p := range []string{"/fast", "/flaky", "/slow"} {
		t0 := time.Now()
		resp, err := http.Get(mesh.URL + p)
		if err != nil {
			fmt.Println(p, err)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("GET %-6s -> %d %q  总耗时 %v\n\n",
			p, resp.StatusCode, string(body), time.Since(t0).Round(time.Millisecond))
	}
}
