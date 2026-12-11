// 47.8 生产版的后端：只做两件事——回 200，以及在有人问的时候报出自己被调过多少次。
package main

import (
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

var hits int64

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/ok", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		fmt.Fprint(w, "ok")
	})

	// 给 ext_authz 之后的正例用：路径不同但都回 200
	mux.HandleFunc("/api/v2", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		fmt.Fprint(w, "v2")
	})

	mux.HandleFunc("/api/v4", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		fmt.Fprint(w, "v4")
	})

	// 慢接口：用来证明「配置生效」和「请求被卡住」是两件事
	mux.HandleFunc("/api/slow", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		time.Sleep(1500 * time.Millisecond)
		fmt.Fprint(w, "slow")
	})

	mux.HandleFunc("/hits", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%d\n", atomic.LoadInt64(&hits))
	})

	srv := &http.Server{Handler: mux}
	srv.SetKeepAlivesEnabled(true)

	ln, err := net.Listen("tcp", "0.0.0.0:8080")
	if err != nil {
		panic(err)
	}
	fmt.Println("backend listening :8080")
	if err := srv.Serve(ln); err != nil {
		panic(err)
	}
}
