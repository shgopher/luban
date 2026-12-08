// 41.2 原理版：本地缓存（L1）+ 分布式缓存（L2）+ 回源保护的最小两级缓存。
//
// L2 用带 500µs 延迟的内存 map 模拟 Redis，DB 用 5ms 延迟模拟。
// 目的不是模拟真实网络，而是把「一次读经过几层、每层命中率多少、平均延迟怎么算」
// 变成可复现的数字。生产版见 ../41.2-redis-two-level。
package main

import (
	"container/list"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ---------- L1：进程内 LRU + TTL ----------

type lruEntry struct {
	key string
	val string
	exp time.Time
}

type Local struct {
	mu    sync.Mutex
	cap   int
	ll    *list.List // 前端是最近使用，后端是待淘汰
	items map[string]*list.Element
}

func NewLocal(capacity int) *Local {
	return &Local{cap: capacity, ll: list.New(), items: map[string]*list.Element{}}
}

func (l *Local) Get(k string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	el, ok := l.items[k]
	if !ok {
		return "", false
	}
	e := el.Value.(*lruEntry)
	if time.Now().After(e.exp) { // TTL 是广播丢失时的兜底
		l.ll.Remove(el)
		delete(l.items, k)
		return "", false
	}
	l.ll.MoveToFront(el)
	return e.val, true
}

func (l *Local) Set(k, v string, ttl time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if el, ok := l.items[k]; ok {
		e := el.Value.(*lruEntry)
		e.val, e.exp = v, time.Now().Add(ttl)
		l.ll.MoveToFront(el)
		return
	}
	// 容量满时淘汰最久未使用的 key；不设上限就是内存泄漏。
	for l.ll.Len() >= l.cap {
		back := l.ll.Back()
		l.ll.Remove(back)
		delete(l.items, back.Value.(*lruEntry).key)
	}
	el := l.ll.PushFront(&lruEntry{key: k, val: v, exp: time.Now().Add(ttl)})
	l.items[k] = el
}

func (l *Local) Del(k string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if el, ok := l.items[k]; ok {
		l.ll.Remove(el)
		delete(l.items, k)
	}
}

// ---------- L2：模拟 Redis，带固定网络延迟 ----------

type FakeRedis struct {
	mu      sync.Mutex
	data    map[string]string
	latency time.Duration
}

func NewFakeRedis(latency time.Duration) *FakeRedis {
	return &FakeRedis{data: map[string]string{}, latency: latency}
}

func (r *FakeRedis) Get(k string) (string, bool) {
	time.Sleep(r.latency)
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.data[k]
	return v, ok
}

func (r *FakeRedis) Set(k, v string) {
	time.Sleep(r.latency)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[k] = v
}

func (r *FakeRedis) Del(k string) {
	time.Sleep(r.latency)
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.data, k)
}

// ---------- 两级缓存 + singleflight ----------

type call struct {
	wg  sync.WaitGroup
	val string
}

type Cache struct {
	l1       *Local
	l2       *FakeRedis
	load     func(string) string
	mtx      sync.Mutex
	inflight map[string]*call

	hit1, hit2, hitDB, merged atomic.Int64
}

func NewCache(l1 *Local, l2 *FakeRedis, load func(string) string) *Cache {
	return &Cache{l1: l1, l2: l2, load: load, inflight: map[string]*call{}}
}

func (c *Cache) Get(k string) (string, string) {
	if v, ok := c.l1.Get(k); ok {
		c.hit1.Add(1)
		return v, "L1"
	}
	if v, ok := c.l2.Get(k); ok {
		c.hit2.Add(1)
		c.l1.Set(k, v, time.Second)
		return v, "L2"
	}

	// 同一个 key 只放一个请求回源，其余等结果（防击穿）。
	c.mtx.Lock()
	if cl, ok := c.inflight[k]; ok {
		c.mtx.Unlock()
		c.merged.Add(1)
		cl.wg.Wait()
		return cl.val, "merged"
	}
	cl := &call{}
	cl.wg.Add(1)
	c.inflight[k] = cl
	c.mtx.Unlock()

	v := c.load(k)
	cl.val = v
	cl.wg.Done()
	c.mtx.Lock()
	delete(c.inflight, k)
	c.mtx.Unlock()

	c.hitDB.Add(1)
	c.l2.Set(k, v)
	c.l1.Set(k, v, time.Second)
	return v, "DB"
}

// ---------- 演示 ----------

func main() {
	var dbLoads atomic.Int64
	load := func(k string) string {
		dbLoads.Add(1)
		time.Sleep(5 * time.Millisecond) // 模拟 DB
		return "v-" + k
	}

	c := NewCache(NewLocal(300), NewFakeRedis(500*time.Microsecond), load)

	// 80% 热 key（100 个）、18% 中频（900 个）、2% 冷 key；
	// L1 只放 300 个，中频 key 会被 LRU 挤出去，从而产生 L2 命中。
	const total = 10000
	type stat struct {
		n   int64
		sum time.Duration
	}
	bySrc := map[string]*stat{"L1": {}, "L2": {}, "DB": {}}
	start := time.Now()
	for i := 0; i < total; i++ {
		var key string
		switch m := i % 100; {
		case m < 80:
			key = fmt.Sprintf("hot:%03d", i%100)
		case m < 98:
			key = fmt.Sprintf("mid:%03d", i%900)
		default:
			key = fmt.Sprintf("cold:%05d", i)
		}
		t0 := time.Now()
		_, src := c.Get(key)
		d := time.Since(t0)
		if s, ok := bySrc[src]; ok {
			s.n++
			s.sum += d
		}
	}
	elapsed := time.Since(start)

	fmt.Println("== ① 10000 次读的真实命中与延迟 ==")
	for _, name := range []string{"L1", "L2", "DB"} {
		s := bySrc[name]
		avg := time.Duration(0)
		if s.n > 0 {
			avg = s.sum / time.Duration(s.n)
		}
		fmt.Printf("%-3s 命中 %5d 次（%5.1f%%），平均 %v\n", name, s.n, float64(s.n)*100/total, avg.Round(time.Nanosecond))
	}
	fmt.Printf("整体平均延迟 = %v，总耗时 = %v\n", (elapsed / total).Round(time.Microsecond), elapsed.Round(time.Millisecond))

	// 50 个并发请求同时读一个全新的 key：只应回源 1 次。
	base := dbLoads.Load()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Get("new:key")
		}()
	}
	wg.Wait()
	fmt.Printf("\n== ② 50 并发同时读冷 key：回源 %d 次（合并 %d 次）==\n",
		dbLoads.Load()-base, c.merged.Load())

	fmt.Printf("\n统计：L1=%d L2=%d DB=%d\n", c.hit1.Load(), c.hit2.Load(), c.hitDB.Load())
}
