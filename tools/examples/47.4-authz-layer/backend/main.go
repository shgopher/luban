// 资源服务：只做「这个资源归不归你」的授权 + 自己的并发闸门。
// 它信任的只有网关注入的 X-User-Id（生产上这个 header 要由 mTLS 通道或签名保证，
// 不是「在内网就可信」）。
package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

const owner = "alice" // 演示：order-1 属于 alice

var guard = make(chan struct{}, 200) // 单实例并发上限，见正文的三条公式
var busy, served atomic.Int64

func orderHandler(w http.ResponseWriter, r *http.Request) {
	// ① 授权：只有资源归属方能退这个订单。网关做不到这件事，它不知道订单属于谁。
	uid := r.Header.Get("X-User-Id")
	if uid == "" {
		http.Error(w, "no identity", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodPost && uid != owner {
		http.Error(w, "forbidden: order-1 belongs to "+owner, http.StatusForbidden)
		return
	}

	// ② 并发闸门：满了立刻 429，不排队（排队会把 P99 转嫁给调用方）
	select {
	case guard <- struct{}{}:
		defer func() { <-guard }()
	case <-r.Context().Done():
		return
	default:
		busy.Add(1)
		w.Header().Set("Retry-After", "1")
		http.Error(w, "busy", http.StatusTooManyRequests)
		return
	}

	if r.URL.Query().Get("slow") != "" {
		time.Sleep(300 * time.Millisecond) // 演示：慢依赖占着并发槽
	}
	served.Add(1)
	fmt.Fprintf(w, "ok user=%s scope=%s forged=%s\n",
		uid, r.Header.Get("X-User-Scope"), r.Header.Get("X-Client-User-Id"))
}

func main() {
	if n, err := strconv.Atoi(os.Getenv("GUARD")); err == nil {
		guard = make(chan struct{}, n)
	}
	http.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "served=%d busy_429=%d guard=%d\n", served.Load(), busy.Load(), cap(guard))
	})
	http.HandleFunc("/", orderHandler)
	fmt.Println("backend on :8082, guard =", cap(guard))
	if err := http.ListenAndServe(":8082", nil); err != nil {
		fmt.Println(err)
	}
}
