package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ---------- 一、异步：并行 fan-out ----------

// callDown 模拟一次 100ms 的下游调用。
func callDown(ctx context.Context, name string, d time.Duration) (string, error) {
	select {
	case <-time.After(d):
		return name + ":ok", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func seq(ctx context.Context) time.Duration {
	start := time.Now()
	for _, n := range []string{"user", "order", "coupon"} {
		callDown(ctx, n, 100*time.Millisecond)
	}
	return time.Since(start)
}

func parallel(ctx context.Context) time.Duration {
	start := time.Now()
	var wg sync.WaitGroup
	for _, n := range []string{"user", "order", "coupon"} {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			callDown(ctx, n, 100*time.Millisecond)
		}(n)
	}
	wg.Wait()
	return time.Since(start)
}

// ---------- 二、批处理：摊薄固定成本 ----------

// fakeDB 用 sleep 模拟一次往返：每个 statement 的固定开销 + 每行的开销。
type fakeDB struct {
	stmtCost   time.Duration // 一次往返的固定开销
	perRowCost time.Duration // 每行处理开销
}

func (db fakeDB) insert(n, batch int) time.Duration {
	start := time.Now()
	for sent := 0; sent < n; sent += batch {
		size := min(batch, n-sent)
		time.Sleep(db.stmtCost)
		time.Sleep(time.Duration(size) * db.perRowCost)
	}
	return time.Since(start)
}

// ---------- 三、缓存：击穿与单飞 ----------

// singleFlight 让同一个 key 在同一时刻只有一次回源，其余调用等它的结果。
type singleFlight struct {
	mu sync.Mutex
	m  map[string]*call
}

func newSingleFlight() *singleFlight { return &singleFlight{m: make(map[string]*call)} }

type call struct {
	done chan struct{}
	val  string
	err  error
}

func (g *singleFlight) Do(key string, fn func() (string, error)) (string, error) {
	g.mu.Lock()
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &call{done: make(chan struct{})}
	g.m[key] = c
	g.mu.Unlock()

	c.val, c.err = fn()
	close(c.done)

	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
	return c.val, c.err
}

func main() {
	ctx := context.Background()

	fmt.Println("== 并行 fan-out：3 个下游各 100ms ==")
	fmt.Printf("串行：%v\n", seq(ctx).Round(time.Millisecond))
	fmt.Printf("并行：%v\n", parallel(ctx).Round(time.Millisecond))

	// 先量一下这台机器上 time.Sleep(1ms) 的真实精度：模拟数据里的固定开销就是它。
	var n int64 = 1000
	start := time.Now()
	for i := int64(0); i < n; i++ {
		time.Sleep(time.Millisecond)
	}
	fmt.Printf("\n单次 sleep(1ms) 实测均值：%v（名义 1ms，偏差会被调用次数放大）\n",
		(time.Since(start) / time.Duration(n)).Round(time.Microsecond))

	db := fakeDB{stmtCost: time.Millisecond, perRowCost: 50 * time.Microsecond}
	fmt.Println("\n== 批处理：写入 1000 行 ==")
	single := db.insert(1000, 1)
	fmt.Printf("逐条插入: %v\n", single.Round(time.Millisecond))
	for _, bs := range []int{10, 100, 1000} {
		d := db.insert(1000, bs)
		fmt.Printf("批 %4d 行/批: %-6v 相对逐条 %.1f× 单批延迟 %v\n",
			bs, d.Round(time.Millisecond), float64(single)/float64(d),
			(d / time.Duration(1000/bs)).Round(time.Microsecond))
	}

	fmt.Println("\n== 批处理的双阈值：发 25 条，靠 maxWait 触发 ==")
	demoTen()

	fmt.Println("\n== 击穿与单飞：200 个并发请求同一个 key ==")
	g := newSingleFlight()
	var hits atomic.Int64 // 真实打到 DB 的次数
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g.Do("order:42", func() (string, error) {
				hits.Add(1)
				time.Sleep(20 * time.Millisecond) // 模拟回源
				return "order-42", nil
			})
		}()
	}
	wg.Wait()
	fmt.Printf("请求数 200，回源 %d 次\n", hits.Load())
}
