// fixes：三种修法——互斥锁、原子操作、channel 交接——各跑一遍 4 worker x 1000 次自增。
// 用 go run -race ./fixes 跑，输出三行 1000000 且没有任何 WARNING。
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	const workers, times = 4, 1000

	var mu sync.Mutex
	mutexTotal := 0
	var wg1 sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg1.Add(1)
		go func() {
			defer wg1.Done()
			for j := 0; j < times; j++ {
				mu.Lock()
				mutexTotal++
				mu.Unlock()
			}
		}()
	}
	wg1.Wait()

	var atomicTotal int64
	var wg2 sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			for j := 0; j < times; j++ {
				atomic.AddInt64(&atomicTotal, 1)
			}
		}()
	}
	wg2.Wait()

	ch := make(chan int)
	var wg3 sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg3.Add(1)
		go func() {
			defer wg3.Done()
			for j := 0; j < times; j++ {
				ch <- 1
			}
		}()
	}
	go func() { wg3.Wait(); close(ch) }()
	chanTotal := 0
	for range ch {
		chanTotal++ // 唯一消费方维护计数
	}

	fmt.Println("mutex   :", mutexTotal)
	fmt.Println("atomic  :", atomicTotal)
	fmt.Println("channel :", chanTotal)
}