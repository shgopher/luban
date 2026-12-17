// maprace：两个 goroutine 并发写同一个 map。
// Go 运行时主动检测 map 并发写，直接 fatal error 退出，recover 拦不住。
package main

import "sync"

func main() {
	m := map[int]int{}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				m[i] = j
			}
		}(i)
	}
	wg.Wait()
}