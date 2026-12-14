package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// 原理版：同一份输入（3 个任务）走四种原语，输出确定，能拿纸笔走一遍。
func main() {
	// 1. channel：容量 2，发 3 个。第 3 个必须等消费者取走一个才能发。
	ch := make(chan int, 2)
	ch <- 1
	ch <- 2
	go func() { ch <- 3; close(ch) }()
	count, sum := 0, 0
	for v := range ch {
		count++
		sum += v
	}
	fmt.Printf("channel: count=%d sum=%d\n", count, sum)

	// 2. Mutex：两个 goroutine 各加 1000 次，结果必须是 2000。
	var mu sync.Mutex
	n := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				mu.Lock()
				n++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Printf("mutex: n=%d\n", n)

	// 3. atomic：同样加 2000 次，但用原子类型，不需要锁。
	var a atomic.Int64
	for j := 0; j < 2000; j++ {
		a.Add(1)
	}
	fmt.Printf("atomic: n=%d\n", a.Load())

	// 4. context：30ms 后取消；select 必须走 Done 分支。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	select {
	case <-time.After(200 * time.Millisecond):
		fmt.Println("context: work done")
	case <-ctx.Done():
		fmt.Printf("context: %s\n", ctx.Err())
	}
}
