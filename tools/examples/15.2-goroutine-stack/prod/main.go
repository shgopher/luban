// 15.2 生产版：用真实 Go 运行时 + net/http/pprof 观测 goroutine 的创建、阻塞、退出，
// 并用三个真实失败路径验证「栈增长不是免费」「panic 会结束整个进程」。
// 版本：本机 go1.27.1/darwin/arm64，远程 go1.24.5/linux/amd64；输出只取稳定行，两端逐字一致。
package main

import (
	"fmt"
	"net"
	"net/http"
	_ "net/http/pprof" // 注册 /debug/pprof/goroutine 等端点
	"os"
	"runtime/debug"
	"sync"
	"time"
)

const workers = 5

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "panic":
			panicInGoroutine()
			return
		case "overflow":
			overflow()
			return
		case "recovered":
			recovered()
			return
		}
	}
	serve()
}

func serve() {
	done := make(chan struct{})
	quit := make(chan struct{})
	var onceStop, onceQuit sync.Once
	http.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	http.HandleFunc("/stop", func(w http.ResponseWriter, r *http.Request) {
		onceStop.Do(func() { close(done) })
		w.Write([]byte("stopped"))
	})
	http.HandleFunc("/quit", func(w http.ResponseWriter, r *http.Request) {
		onceQuit.Do(func() { close(quit) })
		w.Write([]byte("quitting"))
	})
	ln, err := net.Listen("tcp", "127.0.0.1:6060")
	if err != nil {
		fmt.Println("listen failed:", err)
		os.Exit(1)
	}
	for i := 0; i < workers; i++ {
		go worker(done)
	}
	fmt.Printf("serve ready workers=%d\n", workers)
	go http.Serve(ln, nil)
	<-quit
}

//go:noinline
func worker(done <-chan struct{}) { <-done }

func panicInGoroutine() { go func() { panic("boom") }(); time.Sleep(50 * time.Millisecond) }

func recovered() {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				fmt.Println("recovered=boom")
			}
		}()
		panic("boom")
	}()
	wg.Wait()
	fmt.Println("process alive=1")
}

//go:noinline
func recurse(n int) {
	var buf [16 << 10]byte
	buf[0] = byte(n)
	recurse(n + 1)
}

func overflow() {
	debug.SetMaxStack(32 << 10)
	recurse(0)
}
