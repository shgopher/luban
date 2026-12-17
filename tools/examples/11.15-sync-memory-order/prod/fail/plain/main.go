package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	var n int64
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); for j := 0; j < 200000; j++ { n++ } }()
	}
	wg.Wait()
	fmt.Printf("plain_counter=%d expected=800000 lost=%d\n", n, 800000-n)

	var v int32
	var c int64
	start := time.Now()
	runtime.GOMAXPROCS(1)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100000; j++ {
				for !atomic.CompareAndSwapInt32(&v, 0, 1) { // 纯自旋，不让出，也不睡眠
				}
				c++
				atomic.StoreInt32(&v, 0)
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		fmt.Printf("pure_spin_1p counter=%d elapsed_ms=%d\n", c, time.Since(start).Milliseconds())
	case <-time.After(3 * time.Second):
		fmt.Printf("pure_spin_1p timeout_after=3s counter=%d\n", atomic.LoadInt64(&c))
	}
}
