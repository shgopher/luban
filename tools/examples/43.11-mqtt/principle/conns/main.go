package main

import (
	"flag"
	"fmt"
	"net"
	"runtime"
	"sync"
	"time"
)

// 量一件事：N 条长连接同时在线时，Go 进程到底多花了多少内存。
//
// 口径说明（重要）：服务端和客户端在同一个进程里，一条连接同时占
// "服务端的 fd" 和 "客户端的 fd"，所以每条连接在 fd 这一列是 2 个。
// 真实设备连接一台 broker 时，一台机器只出一份 fd。
//
// macOS 单个进程的 fd 上限是 kern.maxfilesperproc（本机 10240），
// 所以 N 默认 4000（4000×2=8000 个 fd）。要测更大的 N，去 Linux 上调大 ulimit 再跑。
type mem struct{ heap, stack, sys uint64 }

func snapshot() mem {
	runtime.GC() // 先回收，免得把上一轮的垃圾算进增量
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return mem{m.HeapAlloc, m.StackInuse, m.Sys}
}

func main() {
	n := flag.Int("n", 4000, "同时保持的连接数")
	flag.Parse()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer ln.Close()

	var wg sync.WaitGroup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return // 监听器已关，退出 accept 循环
			}
			wg.Add(1)
			go func() { // 每条连接一个 goroutine + 一个读缓冲，模拟"一条连接一份会话状态"
				defer wg.Done()
				buf := make([]byte, 16)
				for {
					if _, err := c.Read(buf); err != nil {
						return
					}
				}
			}()
		}
	}()

	before := snapshot()
	start := time.Now()
	conns := make([]net.Conn, 0, *n)
	for i := 0; i < *n; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			fmt.Printf("第 %d 条连接失败：%v\n", i, err)
			break
		}
		conns = append(conns, c)
	}
	established := time.Since(start)
	time.Sleep(300 * time.Millisecond) // 等 accept 侧的 goroutine 都起来
	after := snapshot()

	k := float64(len(conns))
	per := func(delta uint64) float64 { return float64(delta) / 1024 / k } // 每条多少 KB

	fmt.Printf("建立 %d 条 TCP 长连接：耗时 %v，约 %.0f 条/秒\n",
		len(conns), established.Round(time.Millisecond), k/established.Seconds())
	fmt.Printf("Go 堆：%.1f MB → %.1f MB（每条 %.2f KB）\n",
		float64(before.heap)/(1<<20), float64(after.heap)/(1<<20), per(after.heap-before.heap))
	fmt.Printf("goroutine 栈：%.1f MB → %.1f MB（每条 %.2f KB）\n",
		float64(before.stack)/(1<<20), float64(after.stack)/(1<<20), per(after.stack-before.stack))
	fmt.Printf("进程 Sys（向系统要的总量）：%.1f MB → %.1f MB（每条 %.2f KB）\n",
		float64(before.sys)/(1<<20), float64(after.sys)/(1<<20), per(after.sys-before.sys))

	// 线性外推只用于量级判断：会话状态（订阅树、未确认消息）还没算进去
	fmt.Printf("按此线性外推 100 万条：堆 %.1f GB + 栈 %.1f GB\n",
		1e6*float64(after.heap-before.heap)/1024/k/(1<<20),
		1e6*float64(after.stack-before.stack)/1024/k/(1<<20))

	for _, c := range conns {
		c.Close()
	}
	wg.Wait()
}
