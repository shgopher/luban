package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// 原理版：killed 是标志位，不是电源开关；线程只在检查点看它。
func main() {
	var killed atomic.Bool
	var wg sync.WaitGroup
	buf := make(chan int, 2)   // 模拟每连接 net_buffer（容量 2）
	closed := make(chan struct{}) // close 模拟 KILL CONNECTION
	wg.Add(1)
	go func() {
		defer wg.Done()
		for row := 1; row <= 5; row++ {
			if killed.Load() { fmt.Println("server: checkpoint 看到 killed=true，退出"); return }
			fmt.Printf("server: checkpoint %d，killed=false\n", row)
			select {
			case buf <- row:
				fmt.Printf("server: 第 %d 行写入 net_buffer\n", row)
			case <-closed:
				fmt.Println("server: 连接已关，网络写失败返回，退出")
				return
			}
		}
	}()
	fmt.Printf("client: 读走 2 行 <%d> <%d>，之后不读\n", <-buf, <-buf)
	for len(buf) < 2 { time.Sleep(10 * time.Millisecond) }
	time.Sleep(50 * time.Millisecond)
	fmt.Printf("client: net_buffer 已满，len=%d，server 正在等第 5 行可写\n", len(buf))
	killed.Store(true) // 等价于 KILL QUERY 只置位
	fmt.Println("KILL QUERY：killed 置为 true")
	time.Sleep(200 * time.Millisecond)
	fmt.Println("等 200ms：server 没有新 checkpoint，仍在等网络可写")
	close(closed) // 等价于 KILL CONNECTION 让写失败返回
	wg.Wait()
	fmt.Println("结论：置位不等于结束；只有走到检查点或写失败，线程才退出")
}
