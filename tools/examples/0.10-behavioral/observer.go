package main

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// Bus 是第一版：无缓冲、无取消、串行发布。
type Bus struct{ subs []chan Notice }

func (b *Bus) Subscribe() <-chan Notice {
	ch := make(chan Notice)
	b.subs = append(b.subs, ch)
	return ch
}

func (b *Bus) Publish(e Notice) {
	for _, ch := range b.subs {
		ch <- e
	}
}

// Hub 是修好的一版：显式背压（满了就丢，并计数）。
type Hub struct {
	mu      sync.Mutex
	subs    []chan Notice
	dropped int
}

func (h *Hub) Publish(e Notice) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.subs {
		select {
		case ch <- e:
		default:
			h.dropped++
		}
	}
}

type Notice struct{ N int }

// 丢弃：通道满了就进 default，发布方不阻塞。
func runDrop(n, buf int, perItem time.Duration) (pub time.Duration, got, dropped int) {
	ch := make(chan Notice, buf)
	var received int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range ch {
			atomic.AddInt64(&received, 1)
			time.Sleep(perItem)
		}
	}()

	start := time.Now()
	for i := 0; i < n; i++ {
		select {
		case ch <- Notice{i}:
		default:
			dropped++
		}
	}
	pub = time.Since(start)
	close(ch)
	wg.Wait()
	return pub, int(atomic.LoadInt64(&received)), dropped
}

// 阻塞：无缓冲，发布方等消费者。
func runBlock(n int, perItem time.Duration) (pub time.Duration, got int) {
	ch := make(chan Notice)
	var received int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range ch {
			atomic.AddInt64(&received, 1)
			time.Sleep(perItem)
		}
	}()

	start := time.Now()
	for i := 0; i < n; i++ {
		ch <- Notice{i}
	}
	pub = time.Since(start)
	close(ch)
	wg.Wait()
	return pub, int(atomic.LoadInt64(&received))
}

// 合并最新：只保留最后一个值，消费者按固定节奏取。
func runCoalesce(n int, perItem time.Duration) (pub time.Duration, got int) {
	var latest atomic.Value
	var received int64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(perItem)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if latest.Load() != nil {
					atomic.AddInt64(&received, 1)
				}
			case <-stop:
				return
			}
		}
	}()

	start := time.Now()
	for i := 0; i < n; i++ {
		latest.Store(Notice{i})
	}
	pub = time.Since(start)
	time.Sleep(perItem + perItem/10)
	close(stop)
	<-done
	return pub, int(atomic.LoadInt64(&received))
}

// 泄漏：订阅者挂在 channel 上，发布方已经退出。
func leakDemo(useCtx bool) (before, after int) {
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	before = runtime.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan Notice)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if useCtx {
				select {
				case <-ch:
				case <-ctx.Done():
					return
				}
			} else {
				<-ch
			}
		}()
	}
	cancel()
	if useCtx {
		wg.Wait()
	} else {
		time.Sleep(20 * time.Millisecond)
	}
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	after = runtime.NumGoroutine()

	close(ch) // 清理：让没监听 ctx 的 goroutine 也退出
	wg.Wait()
	return before, after
}
