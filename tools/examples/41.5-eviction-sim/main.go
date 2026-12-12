// 41.5 原理版：同一份请求流，四种淘汰策略各跑一遍，看命中率差多少。
//
// 没有 Redis，没有网络：四个策略都是进程内的最小实现（LRU / LFU / FIFO / 随机），
// 请求流是按 Zipf 分布生成的 20 万次访问，用来回答「策略到底差在哪、差多少」。
//
//	go run .
package main

import (
	"container/list"
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const (
	nKeys    = 10000 // 一共 10000 个不同的 key
	nReqs    = 200000
	capacity = 1000 // 缓存只能留 1000 个（10%）
	alpha    = 1.0  // Zipf 指数：越大越集中，1.0 是常见的真实访问分布
)

// ---------- 请求流 ----------

// zipf 请求流：key 0 最热，被访问的概率正比于 1/(k+1)^alpha。
// 做法：先算每个 key 的累计概率，再用二分查找把均匀随机数映射成 key。
func zipfRequests(seed int64) []int {
	cum := make([]float64, nKeys)
	sum := 0.0
	for k := 0; k < nKeys; k++ {
		sum += 1 / math.Pow(float64(k+1), alpha)
		cum[k] = sum
	}
	r := rand.New(rand.NewSource(seed))
	out := make([]int, nReqs)
	for i := range out {
		u := r.Float64() * sum
		idx := sort.SearchFloat64s(cum, u)
		if idx >= nKeys {
			idx = nKeys - 1
		}
		out[i] = idx
	}
	return out
}

// 均匀请求流：每个 key 被访问的概率完全一样。用来做对照——
// 访问没有热点时，再聪明的策略也救不了命中率。
func uniformRequests(seed int64) []int {
	r := rand.New(rand.NewSource(seed))
	out := make([]int, nReqs)
	for i := range out {
		out[i] = r.Intn(nKeys)
	}
	return out
}

// ---------- 四个策略的公共接口 ----------

type cache interface {
	get(k int) bool // 命中返回 true
	put(k int)      // 未命中后把 key 放进缓存（满了就淘汰一个）
	evictions() int
}

// ---------- LRU：最近最少使用 ----------

type lru struct {
	cap  int
	ll   *list.List             // 双向链表：越靠前越新
	m    map[int]*list.Element  // key → 链表节点，O(1) 找到
	evic int
}

func newLRU(c int) *lru { return &lru{cap: c, ll: list.New(), m: map[int]*list.Element{}} }

func (c *lru) get(k int) bool {
	if e, ok := c.m[k]; ok {
		c.ll.MoveToFront(e) // 访问过就挪到最前面
		return true
	}
	return false
}

func (c *lru) put(k int) {
	if e, ok := c.m[k]; ok {
		c.ll.MoveToFront(e)
		return
	}
	if c.ll.Len() >= c.cap {
		back := c.ll.Back() // 最久没碰过的那个，出局
		c.ll.Remove(back)
		delete(c.m, back.Value.(int))
		c.evic++
	}
	c.m[k] = c.ll.PushFront(k)
}

func (c *lru) evictions() int { return c.evic }

// ---------- FIFO：先进先出 ----------

type fifo struct {
	cap  int
	q    []int
	m    map[int]bool
	evic int
}

func newFIFO(c int) *fifo { return &fifo{cap: c, m: map[int]bool{}} }

func (c *fifo) get(k int) bool { return c.m[k] } // 命中不改变顺序，这是 FIFO 的病根

func (c *fifo) put(k int) {
	if c.m[k] {
		return
	}
	if len(c.q) >= c.cap {
		old := c.q[0] // 最早进来的那个，出局——哪怕它现在还在热
		c.q = c.q[1:]
		delete(c.m, old)
		c.evic++
	}
	c.q = append(c.q, k)
	c.m[k] = true
}

func (c *fifo) evictions() int { return c.evic }

// ---------- 随机 ----------

type rnd struct {
	cap  int
	keys []int
	m    map[int]bool
	r    *rand.Rand
	evic int
}

func newRand(c int) *rnd {
	return &rnd{cap: c, m: map[int]bool{}, r: rand.New(rand.NewSource(7))}
}

func (c *rnd) get(k int) bool { return c.m[k] }

func (c *rnd) put(k int) {
	if c.m[k] {
		return
	}
	if len(c.keys) >= c.cap {
		i := c.r.Intn(len(c.keys)) // 闭着眼扔一个
		delete(c.m, c.keys[i])
		c.keys[i] = c.keys[len(c.keys)-1]
		c.keys = c.keys[:len(c.keys)-1]
		c.evic++
	}
	c.keys = append(c.keys, k)
	c.m[k] = true
}

func (c *rnd) evictions() int { return c.evic }

// ---------- LFU：最不经常使用 ----------
//
// 每次淘汰都扫一遍全部计数找最小的，O(n)。容量只有 1000 时可以接受，
// 生产实现用「频次桶 + 链表」把它降到 O(1)（Redis 的 allkeys-lfu 就是这么做的）。

type lfu struct {
	cap  int
	cnt  map[int]int
	evic int
}

func newLFU(c int) *lfu { return &lfu{cap: c, cnt: map[int]int{}} }

func (c *lfu) get(k int) bool {
	if _, ok := c.cnt[k]; ok {
		c.cnt[k]++
		return true
	}
	return false
}

func (c *lfu) put(k int) {
	if _, ok := c.cnt[k]; ok {
		c.cnt[k]++
		return
	}
	if len(c.cnt) >= c.cap {
		minK, minV := -1, math.MaxInt
		for kk, vv := range c.cnt {
			if vv < minV {
				minK, minV = kk, vv
			}
		}
		delete(c.cnt, minK)
		c.evic++
	}
	c.cnt[k] = 1
}

func (c *lfu) evictions() int { return c.evic }

// ---------- 跑分 ----------

func run(c cache, reqs []int) (hitRate float64) {
	hits := 0
	for _, k := range reqs {
		if c.get(k) {
			hits++
		} else {
			c.put(k)
		}
	}
	return float64(hits) * 100 / float64(len(reqs))
}

func compare(title string, reqs []int) {
	fmt.Printf("=== %s：%d 个 key，%d 次请求，容量 %d ===\n\n", title, nKeys, nReqs, capacity)
	fmt.Printf("%-8s %-10s %-10s\n", "策略", "命中率", "淘汰次数")
	for _, tc := range []struct {
		name string
		mk   func() cache
	}{
		{"LRU", func() cache { return newLRU(capacity) }},
		{"LFU", func() cache { return newLFU(capacity) }},
		{"FIFO", func() cache { return newFIFO(capacity) }},
		{"随机", func() cache { return newRand(capacity) }},
	} {
		c := tc.mk()
		rate := run(c, reqs)
		fmt.Printf("%-8s %-10s %-10d\n", tc.name, fmt.Sprintf("%.1f%%", rate), c.evictions())
	}
	fmt.Println()
}

func main() {
	zipf := zipfRequests(42)
	compare(fmt.Sprintf("Zipf(α=%.1f)", alpha), zipf)
	compare("均匀分布", uniformRequests(42))

	// 容量翻倍后的收益：判断「加内存」值不值
	fmt.Println("=== 容量翻倍（Zipf 流，LRU）===")
	for _, cap2 := range []int{1000, 2000, 4000} {
		rate := run(newLRU(cap2), zipf)
		fmt.Printf("容量 %-6d 命中率 %.1f%%  未命中（要回源）%.1f%%\n", cap2, rate, 100-rate)
	}
}
