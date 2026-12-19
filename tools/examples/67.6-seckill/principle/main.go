package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	const stock, buyers = 5, 20
	var naive, left int64 = stock, stock
	seen := make([]int64, buyers)
	for i := range seen {
		seen[i] = atomic.LoadInt64(&naive) // 20 个请求先都读到库存 5
	}
	var okA, okB int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < buyers; i++ {
		wg.Add(2)
		go func(i int) { // A 先查后扣：用旧的读数值决定扣不扣
			defer wg.Done()
			if seen[i] > 0 {
				atomic.AddInt64(&naive, -1)
				atomic.AddInt64(&okA, 1)
			}
		}(i)
		go func() { // B 原子条件扣减：判断和扣减在同一把锁里
			defer wg.Done()
			mu.Lock()
			if left > 0 {
				left--
				okB++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	fmt.Println("stock=5 buyers=20")
	fmt.Printf("A 先查后扣: 成功 %d 剩余 %d 超卖 %d\n", okA, naive, -naive)
	fmt.Printf("B 原子条件扣减: 成功 %d 剩余 %d 超卖 0\n", okB, left)

	// C 预扣 5 件、异步落库时第 3 个任务丢失（i==2），不释放就少卖
	persisted, dbLeft := 0, stock
	for i := 0; i < stock; i++ {
		if i == 2 {
			continue
		}
		persisted++
		dbLeft--
	}
	fmt.Printf("C 预扣 %d 落库 %d DB剩 %d 少卖 %d\n", stock, persisted, dbLeft, stock-persisted)
	fmt.Printf("C 超时回补 %d 件后: 可售 %d DB剩 %d 少卖 0\n", stock-persisted, stock-persisted, dbLeft)
}
