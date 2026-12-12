// 41.3 原理版：三种「缓存没挡住数据库」的故障，用内存结构复现。
//
// 三个实验各自回答一个问题：
//   ① 穿透：查不到的数据没有东西可缓存，靠什么把回源次数压下来？
//   ② 雪崩：一批 key 同一秒失效，TTL 抖动到底把峰值摊掉了多少？
//   ③ 击穿：一个热 key 刚失效，互斥重建和逻辑过期差的到底是什么？
//
// 全部用内存结构，不装 Redis、不连 MySQL，`go run .` 直接跑。
package main

import (
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------- 假 DB：一次查询的耗时由 cost 决定 ----------------

type slowDB struct {
	mu    sync.Mutex
	rows  map[string]string
	calls int64
	cost  time.Duration
}

func newSlowDB(cost time.Duration) *slowDB {
	return &slowDB{rows: map[string]string{}, cost: cost}
}

// Get 是唯一被统计的出口。calls 只在这里加一，所以「回源次数」就是它的值。
func (d *slowDB) Get(k string) (string, bool) {
	atomic.AddInt64(&d.calls, 1)
	if d.cost > 0 {
		time.Sleep(d.cost) // 模拟一次走索引的查询
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.rows[k]
	return v, ok
}

func (d *slowDB) Put(k, v string) {
	d.mu.Lock()
	d.rows[k] = v
	d.mu.Unlock()
}

func (d *slowDB) Calls() int64 { return atomic.LoadInt64(&d.calls) }

// ---------------- ① 穿透：参数校验挡量级，空值缓存挡重复 ----------------

const (
	nullMark = "\x00" // 空值占位：一个正常商品名里不会出现的字节
	minID    = 100000 // 本系统 ID 从 10 万起
	maxID    = 999999
)

// legal 是入口校验：格式不合法、超出 ID 段的请求根本不进缓存和 DB。
func legal(id int) bool { return id >= minID && id <= maxID }

// nullCache 是「空值缓存」：查过确实不存在，也把这件事记下来，TTL 短。
type nullCache struct {
	mu      sync.Mutex
	vals    map[int]string
	expires map[int]time.Time
	db      *slowDB
	ttl     time.Duration
}

func newNullCache(db *slowDB, ttl time.Duration) *nullCache {
	return &nullCache{vals: map[int]string{}, expires: map[int]time.Time{}, db: db, ttl: ttl}
}

func (c *nullCache) Get(id int) (string, bool) {
	c.mu.Lock()
	if v, ok := c.vals[id]; ok && time.Now().Before(c.expires[id]) {
		c.mu.Unlock()
		return v, v != nullMark
	}
	c.mu.Unlock()

	v, ok := c.db.Get(fmt.Sprintf("product:%d", id))
	if !ok {
		v = nullMark // 把「没有」也存下来，否则下次还要再问一遍 DB
	}
	c.mu.Lock()
	c.vals[id], c.expires[id] = v, time.Now().Add(c.ttl)
	c.mu.Unlock()
	return v, ok
}

// 造 10 万个请求：9 万个非法参数，1 万个格式合法但不存在的 ID（1000 个 ID 各 10 次）。
func penetrationWorkload() (bad, goodIDs, goodHits []int) {
	bad = make([]int, 0, 90000)
	for i := 0; i < 60000; i++ {
		bad = append(bad, -1-i) // 负数：扫号脚本的典型手法
	}
	for i := 0; i < 30000; i++ {
		bad = append(bad, maxID+1+i) // 超出 ID 段
	}
	goodIDs = make([]int, 1000)
	for i := range goodIDs {
		goodIDs[i] = 900000 + i // 格式合法，但库里没有
	}
	goodHits = make([]int, 0, 10000)
	for i := 0; i < 10; i++ {
		goodHits = append(goodHits, goodIDs...)
	}
	return bad, goodIDs, goodHits
}

func experimentPenetration() {
	bad, _, goodHits := penetrationWorkload()

	// A：完全不设防。非法参数也走缓存、也回源。
	d1 := newSlowDB(0)
	for _, id := range bad {
		d1.Get(fmt.Sprintf("product:%d", id))
	}
	for _, id := range goodHits {
		d1.Get(fmt.Sprintf("product:%d", id))
	}
	fmt.Printf("   无保护：10 万次请求 → DB %d 次\n", d1.Calls())

	// B：只加参数校验。非法参数在门口被拒，合法但不存在的仍然每次回源。
	d2 := newSlowDB(0)
	for _, id := range bad {
		if legal(id) {
			d2.Get(fmt.Sprintf("product:%d", id))
		}
	}
	for _, id := range goodHits {
		if legal(id) {
			d2.Get(fmt.Sprintf("product:%d", id))
		}
	}
	fmt.Printf("   只加参数校验：10 万次请求 → DB %d 次\n", d2.Calls())

	// C：参数校验 + 空值缓存。同一个不存在的 ID 只回源一次。
	d3 := newSlowDB(0)
	c := newNullCache(d3, 60*time.Second)
	for _, id := range bad {
		if legal(id) {
			c.Get(id)
		}
	}
	for _, id := range goodHits {
		if legal(id) {
			c.Get(id)
		}
	}
	fmt.Printf("   再加空值缓存：10 万次请求 → DB %d 次（1000 个 key 各回源一次）\n", d3.Calls())
}

// ---------------- ② 雪崩：TTL 抖动把「一个点」摊成「一条带」 ----------------

func experimentAvalanche() {
	const keys = 1000
	const ttl = 600 * time.Second
	r := rand.New(rand.NewSource(42)) // 固定种子，输出可复跑

	// peak 把「过期时刻」按 10 秒分桶，返回最忙那一桶有几个 key。
	peak := func(offsets []time.Duration) (int, int) {
		bucket := map[int]int{}
		for _, off := range offsets {
			bucket[int(off/(10*time.Second))]++
		}
		max, nonEmpty := 0, len(bucket)
		for _, n := range bucket {
			if n > max {
				max = n
			}
		}
		return max, nonEmpty
	}

	base := make([]time.Duration, keys)   // 不抖动：全部 600s
	jitter := make([]time.Duration, keys) // 抖动 ±10%：540s–660s
	for i := 0; i < keys; i++ {
		base[i] = ttl
		jitter[i] = time.Duration(float64(ttl) * (1 + 0.1*(2*r.Float64()-1)))
	}

	p1, s1 := peak(base)
	p2, s2 := peak(jitter)
	fmt.Printf("   无抖动：过期限于 %d 个 10 秒桶，最忙一桶 %d 个 key 同时失效\n", s1, p1)
	fmt.Printf("   抖动 ±10%%：摊到 %d 个 10 秒桶，最忙一桶 %d 个 key 同时失效\n", s2, p2)
}

// ---------------- ③ 击穿：互斥重建 vs 逻辑过期 ----------------

// hotKey 是一个「刚刚逻辑过期」的热点缓存：value 里带着过期时刻，key 本身不删。
type hotKey struct {
	mu         sync.Mutex
	cond       *sync.Cond
	val        string
	expireAt   time.Time
	refreshing bool // 是否已有 goroutine 在回源
	db         *slowDB
	ttl        time.Duration
}

func newHotKey(db *slowDB, ttl time.Duration) *hotKey {
	h := &hotKey{
		db:       db,
		ttl:      ttl,
		val:      "v1",
		expireAt: time.Now().Add(-time.Second), // 已经过期 1 秒
	}
	h.cond = sync.NewCond(&h.mu)
	return h
}

// mutexGet：只放一个请求回源，其余在 cond 上等它把新值填好。
func (h *hotKey) mutexGet() (string, time.Duration) {
	start := time.Now()
	h.mu.Lock()
	for h.refreshing {
		h.cond.Wait()
	}
	if time.Now().Before(h.expireAt) {
		v := h.val
		h.mu.Unlock()
		return v, time.Since(start)
	}
	h.refreshing = true
	h.mu.Unlock()

	v, _ := h.db.Get("product:hot")

	h.mu.Lock()
	h.val, h.expireAt, h.refreshing = v, time.Now().Add(h.ttl), false
	h.cond.Broadcast()
	h.mu.Unlock()
	return v, time.Since(start)
}

// staleGet：先把旧值给出去，再让一个 goroutine 去后台刷新，用户不等。
func (h *hotKey) staleGet() (string, time.Duration) {
	start := time.Now()
	h.mu.Lock()
	v := h.val
	if time.Now().After(h.expireAt) && !h.refreshing {
		h.refreshing = true
		go func() {
			nv, _ := h.db.Get("product:hot")
			h.mu.Lock()
			h.val, h.expireAt, h.refreshing = nv, time.Now().Add(h.ttl), false
			h.mu.Unlock()
		}()
	}
	h.mu.Unlock()
	return v, time.Since(start)
}

// rawGet：不设防，谁 miss 谁回源。
func rawGet(h *hotKey) (string, time.Duration) {
	start := time.Now()
	v, _ := h.db.Get("product:hot")
	return v, time.Since(start)
}

func pct(ds []time.Duration, p float64) time.Duration {
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[int(float64(len(s)-1)*p)]
}

func experimentBreakdown() {
	const concurrency = 200
	run := func(name string, get func(*hotKey) (string, time.Duration)) {
		d := newSlowDB(20 * time.Millisecond) // 一次回源 20ms
		h := newHotKey(d, time.Minute)
		d.Put("product:hot", "v2") // DB 里已经是新值

		lats := make([]time.Duration, concurrency)
		var stale int64
		var wg sync.WaitGroup
		for i := 0; i < concurrency; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				v, lat := get(h)
				lats[i] = lat
				if v == "v1" {
					atomic.AddInt64(&stale, 1) // 返回了旧值
				}
			}(i)
		}
		wg.Wait()
		fmt.Printf("   %-8s DB %3d 次；旧值 %3d / 新值 %3d；P50 %-9v P99 %v\n",
			name, d.Calls(), stale, concurrency-int(stale),
			pct(lats, 0.50).Round(time.Microsecond), pct(lats, 0.99).Round(time.Microsecond))
	}
	run("无保护", rawGet)
	run("互斥重建", func(h *hotKey) (string, time.Duration) { return h.mutexGet() })
	run("逻辑过期", func(h *hotKey) (string, time.Duration) { return h.staleGet() })
}

func main() {
	fmt.Println("① 穿透：10 万次请求，其中 9 万次非法参数、1 万次合法但不存在")
	experimentPenetration()

	fmt.Println("\n② 雪崩：1000 个 key 同一时刻预热，TTL = 600s")
	experimentAvalanche()

	fmt.Println("\n③ 击穿：一个热 key 刚过期，200 个并发请求同时到达")
	experimentBreakdown()
}
