// 43.5 正文引用的两个数字都来自这里：
//  1. 生产 200ms/条、消费 400ms/条时，“最后一条发送”被拖后多久；
//  2. 无界队列塞 100 万条不消费，堆涨多少。
//
// 跑法：go run ./measure（本目录相对 tools/examples/43.5-queue）
package main

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/onexstack/go-sample-queue/queue"
)

const n = 5

// 对照组：生产者和消费者之间只有一个无缓冲 channel（会合点）
func plain() (lastSend, done int64) {
	ch := make(chan *queue.Task)
	start := time.Now()
	go func() {
		for i := 0; i < n; i++ {
			ch <- &queue.Task{ID: i, Data: fmt.Sprintf("Task #%d", i)}
			if i == n-1 {
				lastSend = time.Since(start).Milliseconds()
			}
			time.Sleep(200 * time.Millisecond)
		}
		close(ch)
	}()
	for range ch {
		time.Sleep(400 * time.Millisecond)
	}
	return lastSend, time.Since(start).Milliseconds()
}

// 实验组：中间插一层 list 队列
func withQueue() (lastSend, done int64) {
	inp := make(chan *queue.Task)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := queue.OutQueue(ctx, queue.InpQueue(inp))
	start := time.Now()
	go func() {
		for i := 0; i < n; i++ {
			inp <- &queue.Task{ID: i, Data: fmt.Sprintf("Task #%d", i)}
			if i == n-1 {
				lastSend = time.Since(start).Milliseconds()
			}
			time.Sleep(200 * time.Millisecond)
		}
		close(inp)
	}()
	for range out {
		time.Sleep(400 * time.Millisecond)
	}
	done = time.Since(start).Milliseconds() // 最后一条处理完的时刻
	time.Sleep(2 * time.Second)             // 等 outProcess 收尾（不计入 done）
	return lastSend, done
}

func main() {
	fmt.Printf("== 1. 速率解耦：生产 200ms/条、消费 400ms/条，共 %d 条 ==\n", n)
	ls, done := plain()
	fmt.Printf("无缓冲 channel：最后一条发出于 %dms，全部处理完于 %dms\n", ls, done)
	ls, done = withQueue()
	fmt.Printf("加一层队列  ：最后一条发出于 %dms，全部处理完于 %dms\n", ls, done)

	fmt.Printf("\n== 2. 无界内存：塞 100 万条、不消费 ==\n")
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	inp := make(chan *queue.Task)
	_ = queue.OutQueue(ctx, queue.InpQueue(inp)) // 消费者不读 out，队列只进不出
	const total = 1_000_000
	for i := 0; i < total; i++ {
		inp <- &queue.Task{ID: i, Data: fmt.Sprintf("D%d", i)}
	}
	time.Sleep(500 * time.Millisecond) // 等 inpProcess 把 channel 里的搬完
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	used := float64(after.HeapAlloc-before.HeapAlloc) / (1 << 20)
	fmt.Printf("堆：%.1fMB → %.1fMB，涨 %.1fMB，约 %.0f B/条\n",
		float64(before.HeapAlloc)/(1<<20), float64(after.HeapAlloc)/(1<<20), used, used*(1<<20)/total)
	fmt.Printf("存活对象约 %d 万个（每条一个 Task + 一个链表元素）\n", 2*total/10000)
}
