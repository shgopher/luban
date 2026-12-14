package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	_ "net/http/pprof" // 把 /debug/pprof/* 注册到默认路由器
	"os"
	"runtime"
	"sync"
	"time"
)

var (
	mu      sync.Mutex
	counter int
	buf     = make([]byte, 4096)
	live    [][]byte
)

// hotHash：让 CPU 真的花在 sha256 上。
func hotHash(n int) {
	var sum [32]byte
	for i := 0; i < n; i++ {
		sum = sha256.Sum256(buf)
		buf[0] = sum[0]
	}
}

// allocHot：制造稳定分配；live 保留最后一批，让 inuse_space 也看得见。
func allocHot(n int) [][]byte {
	out := make([][]byte, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, make([]byte, 1024))
	}
	return out
}

// lockWork：临界区里睡一小会儿，制造锁竞争（block/mutex 样本）。
func lockWork(n int) {
	for i := 0; i < n; i++ {
		mu.Lock()
		counter++
		time.Sleep(20 * time.Microsecond)
		mu.Unlock()
	}
}

// blockWork：无缓冲 channel，发送方在等接收方，制造 off-CPU 等待。
func blockWork(n int) {
	ch := make(chan int)
	go func() {
		for range ch {
			time.Sleep(200 * time.Microsecond) // 收慢一点，让发送方真的在 channel 上等
		}
	}()
	for i := 0; i < n; i++ {
		ch <- i
	}
	close(ch)
}

func main() {
	rate := 0
	if os.Getenv("BLOCK_RATE") == "1" {
		rate = 1
		runtime.SetBlockProfileRate(1)
		runtime.SetMutexProfileFraction(1)
	}
	fmt.Printf("server up: block_rate=%d\n", rate)
	// 四路竞争同一把锁；另有一路持续算 sha256 并周期性分配。
	for g := 0; g < 4; g++ {
		go func() {
			for {
				lockWork(100)
			}
		}()
	}
	go func() {
		n := 0
		for {
			hotHash(256)
			n++
			if n%10 == 0 {
				live = allocHot(4096)
			}
			blockWork(100)
		}
	}()
	if err := http.ListenAndServe("127.0.0.1:6060", nil); err != nil {
		fmt.Println("listen:", err)
	}
}
