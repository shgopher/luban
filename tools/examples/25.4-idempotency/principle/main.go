package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// 原理版：用一次原子比较交换模拟数据库唯一约束的裁决。
// 状态放在切片里，不用 map；读者可以逐行看到「谁赢、结果存哪、第二次读什么」。
const (
	unprocessed int32 = 0
	processed   int32 = 1
)

type ledger struct {
	state  []int32 // 每个键的状态：0 未处理，1 已处理
	result []string
}

func run(n int, sameKey bool, startBalance int64) (winners int64, balance int64, last string) {
	l := ledger{state: make([]int32, n), result: make([]string, n)}
	balance = startBalance
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		idx := i
		if sameKey {
			idx = 0 // 重试复用同一个键
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// 这就是唯一约束的抽象：只有一个请求能把 0 改成 1。
			if !atomic.CompareAndSwapInt32(&l.state[idx], unprocessed, processed) {
				return
			}
			atomic.AddInt64(&balance, -10)
			l.result[idx] = "OK: 扣款 10（本键首次）"
			atomic.AddInt64(&winners, 1)
		}(idx)
	}
	wg.Wait()

	if sameKey {
		return winners, balance, l.result[0]
	}
	return winners, balance, l.result[n-1]
}

func main() {
	w1, b1, r1 := run(100, true, 1000)
	fmt.Printf("同一把键：100 个请求，胜出 %d 次，余额 %d，重试看到「%s」\n", w1, b1, r1)

	w2, b2, r2 := run(100, false, 1000)
	fmt.Printf("每次新键：100 个请求，胜出 %d 次，余额 %d，最后一次看到「%s」\n", w2, b2, r2)
}
