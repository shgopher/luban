// 生产版用的最小 HTTP 服务：静态编译进 scratch 镜像，不需要拉任何公共镜像。
// /readyz 可被 /unready 关掉，/crash 让进程退出，用来制造真实的探针失败。
package main

import (
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

var ready atomic.Bool

func main() {
	// preStop 用同一个二进制充当 sleep，避免 scratch 镜像里没有 sh。
	if len(os.Args) > 1 && os.Args[1] == "sleep" {
		time.Sleep(5 * time.Second)
		return
	}
	version := os.Getenv("VERSION")
	if version == "" {
		version = "unknown"
	}
	ready.Store(true)
	http.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "not-ready")
			return
		}
		fmt.Fprint(w, "ready")
	})
	http.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "alive") })
	http.HandleFunc("/unready", func(w http.ResponseWriter, r *http.Request) { ready.Store(false); fmt.Fprint(w, "readiness off") })
	http.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) { ready.Store(true); fmt.Fprint(w, "readiness on") })
	http.HandleFunc("/crash", func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("CRASH endpoint hit, exiting")
		os.Exit(1)
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, "version=%s\n", version) })
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGTERM)
		<-c
		fmt.Printf("SIGTERM received at %s, draining in-flight requests\n", time.Now().Format(time.RFC3339Nano))
		time.Sleep(2 * time.Second)
		fmt.Printf("in-flight done at %s, exiting\n", time.Now().Format(time.RFC3339Nano))
		os.Exit(0)
	}()
	fmt.Printf("server version=%s started at %s\n", version, time.Now().Format(time.RFC3339Nano))
	if err := http.ListenAndServe(":8080", nil); err != nil {
		fmt.Println("listen error:", err)
		os.Exit(2)
	}
}
