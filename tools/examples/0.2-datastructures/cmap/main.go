// 这个程序故意并发读写 map，用来观察 runtime 的反应。
// 它会以 fatal error 退出，recover 不住，这是演示的一部分。
package main

import (
	"fmt"
	"sync"
)

func main() {
	// 故意试一下 recover：fatal error 不是 panic，这行永远不会打印。
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recover 住了：", r)
		}
	}()

	m := make(map[int]int)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 1_000_000; i++ {
			m[i] = i
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 1_000_000; i++ {
			_ = m[i]
		}
	}()
	wg.Wait()
	fmt.Println("没触发检测：数据可能已经被写坏，但进程还活着")
}
