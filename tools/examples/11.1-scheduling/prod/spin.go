package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"
)

// 有限时运行的忙循环：只用于把「可运行线程数 > CPU 配额」跑出来。
func main() {
	workers := 4
	if len(os.Args) > 1 {
		n, err := strconv.Atoi(os.Args[1])
		if err != nil || n < 1 || n > 64 {
			fmt.Println("bad worker count; want 1..64")
			os.Exit(2)
		}
		workers = n
	}
	runtime.GOMAXPROCS(workers)

	done := make(chan struct{})
	fmt.Printf("pid=%d workers=%d\n", os.Getpid(), workers)
	for i := 0; i < workers; i++ {
		go func(id int) {
			runtime.LockOSThread() // 让 goroutine 占住一个操作系统线程
			defer runtime.UnlockOSThread()
			for {
				select {
				case <-done:
					return
				default:
				}
			}
		}(i)
	}

	time.Sleep(6 * time.Second)
	close(done)
	time.Sleep(200 * time.Millisecond)
}
