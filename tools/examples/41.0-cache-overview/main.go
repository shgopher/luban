// 第 41 章「缓存 · 概论」的配套演示：三个实验，对应这一章的三根轴。
//
//	实验一 命中率：同一批读请求，缓存命中率 0% / 90% / 99% 时，耗时和回源量差多少。
//	实验二 陈旧窗口：先写库、再删缓存，为什么还能读到旧值（并发下的回填顺序）。
//	实验三 失效通道：一批 key 同时到期 vs 把 TTL 打散，数据库在同一刻被压到多少并发。
//
// 全部只用标准库，`go run .` 直接跑；不依赖 Redis，也不起任何端口。
package main

import (
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// fakeDB 假装是数据库：每次查询 sleep 2ms，用一个容量固定的「连接池」
// 限制它能同时处理多少条查询，并记录被查了多少次、峰值并发、最早最晚的回源时刻。
type fakeDB struct {
	mu      sync.Mutex
	store   map[string]string
	latency time.Duration
	pool    chan struct{}
	queries atomic.Int64
	cur     atomic.Int64
	peak    atomic.Int64
	first   atomic.Int64 // 第一次回源的时刻（纳秒）
	last    atomic.Int64 // 最近一次回源的时刻
}

func newDB(latency time.Duration, poolSize int) *fakeDB {
	return &fakeDB{store: map[string]string{}, latency: latency, pool: make(chan struct{}, poolSize)}
}

func (d *fakeDB) Get(key string) string {
	d.queries.Add(1)
	now := time.Now().UnixNano()
	d.first.CompareAndSwap(0, now)
	for {
		old := d.last.Load()
		if now <= old || d.last.CompareAndSwap(old, now) {
			break
		}
	}

	d.pool <- struct{}{} // 连接池满了就在这里排队，真实数据库也是这样
	defer func() { <-d.pool }()

	n := d.cur.Add(1)
	defer d.cur.Add(-1)
	for {
		p := d.peak.Load()
		if n <= p || d.peak.CompareAndSwap(p, n) {
			break
		}
	}

	d.mu.Lock()
	v, ok := d.store[key] // 查询开始执行时读到的就是这一版，之后库里怎么改都与它无关
	d.mu.Unlock()
	if !ok {
		v = "value-of-" + key
	}
	time.Sleep(d.latency)
	return v
}

func (d *fakeDB) Put(key, val string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.store[key] = val
}

// span 是「第一次回源」到「最后一次回源」之间的时间跨度。
func (d *fakeDB) span() time.Duration {
	f, l := d.first.Load(), d.last.Load()
	if f == 0 || l == 0 {
		return 0
	}
	return time.Duration(l - f)
}

// cache 是一层带 TTL 的缓存：key 是数据在缓存里的名字，exp 是它作废的时刻。
type cache struct {
	mu  sync.Mutex
	m   map[string]entry
	get atomic.Int64 // 命中次数
}

type entry struct {
	val string
	exp time.Time
}

func newCache() *cache { return &cache{m: make(map[string]entry)} }

func (c *cache) Get(key string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || now.After(e.exp) { // 到期就等于不存在
		delete(c.m, key)
		return "", false
	}
	c.get.Add(1)
	return e.val, true
}

func (c *cache) Set(key, val string, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key] = entry{val: val, exp: time.Now().Add(ttl)}
}

func (c *cache) Del(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, key)
}

// read 是生产里最常见的那条读路径：先查缓存，没命中就回源，回源之后回填。
// cacheable=false 表示这批 key 回填也留不住（容量不够、刚发布、或本来就不适合缓存）。
func read(c *cache, db *fakeDB, key string, cacheable bool) string {
	if v, ok := c.Get(key, time.Now()); ok {
		return v
	}
	v := db.Get(key) // 回源：缓存里没有，回数据库取一次
	if cacheable {
		c.Set(key, v, 10*time.Minute)
	}
	return v
}

// fmtDur 让「纳秒级」和「毫秒级」都能一眼看懂：#0s# 不算答案。
func fmtDur(d time.Duration) string {
	switch {
	case d < time.Microsecond:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	case d < time.Millisecond:
		return fmt.Sprintf("%.0fµs", float64(d)/float64(time.Microsecond))
	default:
		return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
	}
}

func main() {
	fmt.Println("环境：Go 1.27 · 模拟数据库每次查询 2ms")
	fmt.Println()
	experiment1()
	experiment2()
	experiment3()
}

// 实验一：命中率。200 个 key、2000 次读、32 并发；只改「有多少 key 是缓存兜不住的」。
// 兜不住的 key 回填也留不住，相当于容量不足、刚发布、或本来就不适合缓存的那部分流量。
func experiment1() {
	const (
		keys = 200
		reqs = 2000
		work = 32
		ttl  = 10 * time.Minute
	)

	fmt.Println("实验一：同一批读请求，命中率不同差多少（200 个 key / 2000 次读 / 32 并发）")

	rnd := rand.New(rand.NewSource(42))
	order := make([]int, reqs)
	for i := range order {
		order[i] = rnd.Intn(keys) // 每个 key 被读到的概率一样
	}

	for _, missRate := range []float64{0, 0.10, 0.99} {
		db := newDB(2*time.Millisecond, 64)
		c := newCache()
		cold := int(float64(keys) * missRate)
		for i := 0; i < keys; i++ {
			key := fmt.Sprintf("item:%d", i)
			if i < cold {
				continue // 这些 key 不在缓存里，回填也留不住
			}
			c.Set(key, "v", ttl)
		}

		lat := make([]time.Duration, reqs)
		start := time.Now()
		idx := make(chan int, reqs)
		for i := 0; i < reqs; i++ {
			idx <- i
		}
		close(idx)

		var wg sync.WaitGroup
		for w := 0; w < work; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range idx {
					k := order[i]
					t0 := time.Now()
					read(c, db, fmt.Sprintf("item:%d", k), k >= cold)
					lat[i] = time.Since(t0)
				}
			}()
		}
		wg.Wait()
		total := time.Since(start)

		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		fmt.Printf("  缓存兜不住 %3.0f%% 的 key → 实测命中 %5.1f%% · 回源 %4d 次 · 总耗时 %8s · P50 %8s · P99 %7s\n",
			missRate*100, float64(c.get.Load())/reqs*100, db.queries.Load(),
			fmtDur(total), fmtDur(lat[reqs/2]), fmtDur(lat[reqs*99/100]))
	}
	fmt.Println()
}

// 实验二：陈旧窗口。用 sleep 把读线程与写线程的时序钉死：
// 读线程先开始回源（20ms），5ms 后写线程改库、删缓存，读线程 20ms 才拿着旧值回填。
func experiment2() {
	fmt.Println("实验二：先写库、再删缓存，为什么还是读到旧值")
	db := newDB(20*time.Millisecond, 8)
	db.Put("product:42", "89")
	c := newCache()
	c.Del("product:42") // 缓存里没有这条（过期了）

	started := make(chan struct{})
	done := make(chan struct{})
	var readerSaw string
	go func() { // 读线程：未命中 → 回源 → 回填
		defer close(done)
		close(started)
		v := db.Get("product:42") // 查询一开始读到的就是 89
		readerSaw = v
		c.Set("product:42", v, 10*time.Minute)
	}()

	<-started
	time.Sleep(5 * time.Millisecond) // 读线程的回源还在路上
	t0 := time.Now()
	db.Put("product:42", "79") // 写库
	c.Del("product:42")        // 写完删缓存——手册上的标准动作，一步没省
	<-done                     // 等读线程把 89 回填进缓存
	window := time.Since(t0)

	got, _ := c.Get("product:42", time.Now())
	fmt.Printf("  库里现在是 79，缓存里是 %s（读线程回源时读到的旧值）\n", got)
	fmt.Printf("  脏值窗口：写库 → 回填完成 %s；这期间每个未命中的读都可能把 %s 再写回一次\n",
		fmtDur(window), readerSaw)
	fmt.Println("  它不会自己消失：TTL 到期前，缓存一直把 89 当正确答案返回")
	fmt.Println()
}

// 实验三：失效通道。100 个 key，一批同时到期、一批把 TTL 打散，看同一刻压到数据库上的并发。
func experiment3() {
	const (
		keys    = 100
		rounds  = 6 // 每个 key 被读 6 次
		pool    = 64
		ttlSame = 300 * time.Millisecond
	)

	fmt.Println("实验三：100 个 key 到期，同时到期 vs TTL 打散（连接池 64，远大于正常并发）")

	// ① 同时到期：600 次读在同一个瞬间压上去
	{
		db := newDB(2*time.Millisecond, pool)
		c := newCache()
		for i := 0; i < keys; i++ {
			c.Set(fmt.Sprintf("item:%d", i), "v", ttlSame)
		}
		time.Sleep(ttlSame) // 等到集体到期
		start := time.Now()
		var wg sync.WaitGroup
		for r := 0; r < rounds; r++ {
			for i := 0; i < keys; i++ {
				wg.Add(1)
				go func(k int) {
					defer wg.Done()
					read(c, db, fmt.Sprintf("item:%d", k), true)
				}(i)
			}
		}
		wg.Wait()
		fmt.Printf("  ① 同时到期：回源 %3d 次 · 数据库峰值并发 %2d · 回源挤在 %5s 内 · 读完 %5s\n",
			db.queries.Load(), db.peak.Load(), fmtDur(db.span()), fmtDur(time.Since(start)))
	}

	// ② TTL 打散：每个 key 的到期时刻随机错开 0–120ms
	{
		db := newDB(2*time.Millisecond, pool)
		c := newCache()
		rnd := rand.New(rand.NewSource(7))
		for i := 0; i < keys; i++ {
			c.Set(fmt.Sprintf("item:%d", i), "v", ttlSame+time.Duration(rnd.Intn(120))*time.Millisecond)
		}
		time.Sleep(ttlSame)
		start := time.Now()
		var wg sync.WaitGroup
		for r := 0; r < rounds; r++ {
			for i := 0; i < keys; i++ {
				wg.Add(1)
				go func(k int) {
					defer wg.Done()
					read(c, db, fmt.Sprintf("item:%d", k), true)
				}(i)
			}
			time.Sleep(20 * time.Millisecond) // 6 轮铺开 120ms，正好盖住打散的窗口
		}
		wg.Wait()
		fmt.Printf("  ② TTL 打散：回源 %3d 次 · 数据库峰值并发 %2d · 回源摊到 %5s 内 · 读完 %5s\n",
			db.queries.Load(), db.peak.Load(), fmtDur(db.span()), fmtDur(time.Since(start)))
	}
}
