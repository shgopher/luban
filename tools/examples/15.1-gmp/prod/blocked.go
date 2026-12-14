// 制造「P 全闲、goroutine 全在等」的现场：schedtrace 的 idleprocs 会很高。
package main

import (
	"fmt"
	"runtime"
	"time"
)

func main() {
	ch := make(chan int)
	for i := 0; i < 200; i++ {
		go func() { <-ch }()
	}
	fmt.Printf("go=%s gomaxprocs=%d blocked_goroutines=%d\n",
		runtime.Version(), runtime.GOMAXPROCS(0), runtime.NumGoroutine())
	time.Sleep(600 * time.Millisecond)
	fmt.Printf("after_600ms_goroutines=%d progress=0\n", runtime.NumGoroutine())
}
