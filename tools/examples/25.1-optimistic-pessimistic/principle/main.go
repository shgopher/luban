package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

const writers = 4

// simulate 用一道闸门让四个写者同时出发；act 自己决定“先读”还是“先拿锁”。
func simulate(act func(v, retries *int64, barrier func())) (int64, int64) {
	var v, retries int64
	arrived := make(chan struct{}, writers)
	release := make(chan struct{})
	barrier := func() { arrived <- struct{}{}; <-release } // 等全员到齐再一起走
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			act(&v, &retries, barrier)
		}()
	}
	for i := 0; i < writers; i++ {
		<-arrived
	}
	close(release)
	wg.Wait()
	return v, retries
}

func main() {
	// 1. 无保护：都读到 0，都写回 1 —— 三次更新被覆盖
	v, _ := simulate(func(v, _ *int64, barrier func()) {
		old := atomic.LoadInt64(v)
		barrier()
		atomic.StoreInt64(v, old+1)
	})
	fmt.Printf("无保护       final=%d  丢失=%d\n", v, writers-1)

	// 2. 悲观：先拿互斥锁，锁内读+改，别人排队
	var mu sync.Mutex
	v, _ = simulate(func(v, _ *int64, barrier func()) {
		barrier()
		mu.Lock()
		defer mu.Unlock()
		atomic.StoreInt64(v, atomic.LoadInt64(v)+1)
	})
	fmt.Printf("悲观(互斥锁) final=%d  等待=%d\n", v, writers-1)

	// 3. 乐观：不排队，提交时用 CAS 核对旧值，失败重读重试
	v, retries := simulate(func(v, r *int64, barrier func()) {
		old := atomic.LoadInt64(v) // 先读版本，之后所有人同时提交
		barrier()
		for {
			if atomic.CompareAndSwapInt64(v, old, old+1) {
				return
			}
			atomic.AddInt64(r, 1)
			old = atomic.LoadInt64(v) // 版本被人改过，重读再试
		}
	})
	fmt.Printf("乐观(CAS)    final=%d  重试=%d\n", v, retries)
}
