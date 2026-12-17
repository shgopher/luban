// counter：1000 个 goroutine 各给 counter 加 1 一千次，没有同步。
// 不加 -race 时结果每次不同；加 -race 会报 WARNING: DATA RACE 并以退出码 66 结束。
package main

import (
	"fmt"
	"sync"
)

func main() {
	var counter int
	var wg sync.WaitGroup
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				counter++ // 读-改-写三步，没有同步
			}
		}()
	}
	wg.Wait()
	fmt.Println("counter =", counter, "期望 1000000")
}