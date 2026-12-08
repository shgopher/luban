package main

import (
	"fmt"
	"time"
)

// Item 是批处理里的一条记录。
type Item struct{ ID int }

// Batcher 用双阈值把零散写入攒成批：满 maxSize 或等够 maxWait 就 flush。
type Batcher struct {
	in      chan Item
	maxSize int
	maxWait time.Duration
	flush   func([]Item)
}

// Run 是消费循环，阻塞直到 in 被关闭。
func (b *Batcher) Run() {
	ticker := time.NewTicker(b.maxWait)
	defer ticker.Stop()
	buf := make([]Item, 0, b.maxSize)

	flush := func() {
		if len(buf) == 0 {
			return
		}
		batch := buf
		buf = make([]Item, 0, b.maxSize) // 换一个新切片，不复用正在被处理的
		b.flush(batch)                   // 生产代码里要处理错误和重试
	}

	for {
		select {
		case it, ok := <-b.in:
			if !ok { // channel 关闭：把剩下的刷出去再退出
				flush()
				return
			}
			buf = append(buf, it)
			if len(buf) >= b.maxSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func demoTen() {
	b := &Batcher{
		in:      make(chan Item, 100),
		maxSize: 100,
		maxWait: 50 * time.Millisecond,
		flush:   func(items []Item) { fmt.Printf("flush %d 条\n", len(items)) },
	}
	go b.Run()
	for i := 0; i < 25; i++ {
		b.in <- Item{ID: i} // 不足 100 条，靠 maxWait 触发
	}
	time.Sleep(120 * time.Millisecond)
	close(b.in)
	time.Sleep(10 * time.Millisecond)
}
