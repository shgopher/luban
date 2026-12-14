// 跨 Go 1.24 / 1.27 都能编译：打印运行时的 P 数量、逻辑 CPU 数与 cgroup 配额。
package main

import (
	"fmt"
	"os"
	"runtime"
	"time"
)

var sink int64

func cpuMax() string {
	b, err := os.ReadFile("/sys/fs/cgroup/cpu.max")
	if err != nil {
		return "unavailable"
	}
	return string(b[:len(b)-1])
}

func main() {
	fmt.Printf("go=%s numcpu=%d gomaxprocs=%d cpu.max=%s\n",
		runtime.Version(), runtime.NumCPU(), runtime.GOMAXPROCS(0), cpuMax())
	blocked := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(i int) {
			if i%2 == 0 {
				for j := 0; j < 5000000; j++ {
					sink += int64(j)
				}
			} else {
				<-blocked
			}
		}(i)
	}
	time.Sleep(400 * time.Millisecond)
	close(blocked)
	time.Sleep(100 * time.Millisecond)
	fmt.Printf("goroutines_after=%d\n", runtime.NumGoroutine())
}
