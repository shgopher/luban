package main

import (
	"container/heap"
	"container/list"
	"fmt"
	"math/rand"
	"runtime"
	"sort"
	"time"
)

type item struct {
	id    int
	score int
}

const n = 1_000_000

var keep any

// heapBytes 测构建阶段新增的堆内存。GC 后再读 MemStats，避免把垃圾算进去。
func heapBytes(f func() any) float64 {
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	keep = f() // 必须持有引用，否则会被下一轮 GC 回收
	runtime.ReadMemStats(&b)
	return float64(b.HeapAlloc-a.HeapAlloc) / 1e6
}

func minOf(f func()) time.Duration {
	best := time.Duration(1 << 62)
	for i := 0; i < 5; i++ {
		t0 := time.Now()
		f()
		if d := time.Since(t0); d < best {
			best = d
		}
	}
	return best
}

// ---------- ① 三种容器的内存 ----------

func memDemo() {
	fmt.Println("== ① 100 万条 {id,score}：三种容器的堆内存 ==")
	fmt.Printf("%-30s %12s %12s\n", "容器", "堆内存 MB", "B/元素")

	mb := heapBytes(func() any {
		s := make([]item, n)
		for i := range s {
			s[i] = item{i, i * 7919 % 100003}
		}
		return s
	})
	fmt.Printf("%-30s %12.1f %12.1f\n", "[]item（连续内存）", mb, mb*1e6/n)

	mb = heapBytes(func() any {
		l := list.New()
		for i := 0; i < n; i++ {
			l.PushBack(item{i, i * 7919 % 100003})
		}
		return l
	})
	fmt.Printf("%-30s %12.1f %12.1f\n", "container/list（每元素一块）", mb, mb*1e6/n)

	mb = heapBytes(func() any {
		mm := make(map[int]int, n)
		for i := 0; i < n; i++ {
			mm[i] = i
		}
		return mm
	})
	fmt.Printf("%-30s %12.1f %12.1f\n", "map[int]int（Swiss table）", mb, mb*1e6/n)

	// 跳表：每个节点是一块堆内存，层高按 p=0.25 随机。
	mb = heapBytes(func() any {
		s := newSkipList(42, 0.25)
		for i := 0; i < n; i++ {
			s.Insert(i)
		}
		return s
	})
	fmt.Printf("%-30s %12.1f %12.1f\n", "跳表（p=0.25）", mb, mb*1e6/n)
	keep = nil
	runtime.GC()
	fmt.Println()
}

// ---------- ② Top-K：堆 vs 全量排序 ----------

// minHeap 是「大小为 K 的最小堆」：堆顶是 Top-K 里分数最小的那个。
type minHeap []item

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i].score < h[j].score }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(item)) }
func (h *minHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

func topKHeap(data []item, k int) []item {
	h := make(minHeap, 0, k)
	for _, it := range data {
		switch {
		case h.Len() < k:
			heap.Push(&h, it)
		case it.score > h[0].score:
			h[0] = it // 覆盖堆顶，比 Pop+Push 少一次交换
			heap.Fix(&h, 0)
		}
	}
	out := make([]item, h.Len())
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = heap.Pop(&h).(item)
	}
	return out
}

func topKSort(data []item, k int) []item {
	cp := append([]item(nil), data...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].score > cp[j].score })
	return cp[:k]
}

func topKDemo() {
	fmt.Println("== ② Top-100 / 100 万：最小堆 vs 全量排序 ==")
	fmt.Println("先看 5 条数据、K=3 的小例子：")
	data5 := []item{{1, 30}, {2, 10}, {3, 50}, {4, 20}, {5, 40}}
	h := make(minHeap, 0, 3)
	for _, it := range data5 {
		switch {
		case h.Len() < 3:
			heap.Push(&h, it)
		case it.score > h[0].score:
			h[0] = it
			heap.Fix(&h, 0)
		}
		fmt.Printf("  放入分数 %2d 后，堆内数组 = %v\n", it.score, h)
	}
	out5 := topKHeap(data5, 3)
	fmt.Printf("  Top-3（从大到小）= [%d %d %d]\n", out5[0].score, out5[1].score, out5[2].score)

	data := make([]item, n)
	r := rand.New(rand.NewSource(42))
	for i := range data {
		data[i] = item{i, r.Intn(1_000_000)}
	}
	var hk, sk []item
	th := minOf(func() { hk = topKHeap(data, 100) })
	ts := minOf(func() { sk = topKSort(data, 100) })
	same := true
	for i := range hk {
		if hk[i].score != sk[i].score {
			same = false
			break
		}
	}
	fmt.Printf("最小堆   O(n log K)：%8.2f ms，额外内存 O(K)=%d 条\n", float64(th.Nanoseconds())/1e6, 100)
	fmt.Printf("全量排序 O(n log n)：%8.2f ms，额外内存 O(n)=%d 条（拷贝一份）\n", float64(ts.Nanoseconds())/1e6, n)
	fmt.Printf("两者 Top-100 完全一致：%v；堆法快 %.1f 倍\n", same, float64(ts)/float64(th))
	fmt.Println()
}

// ---------- ③ 预分配：slice 与 map 省的东西不一样 ----------

func appendItems(grow func([]item, item) []item) []item {
	var s []item
	for i := 0; i < n; i++ {
		s = grow(s, item{i, i})
	}
	return s
}

func preallocDemo() {
	fmt.Println("== ③ 100 万条：预分配到底省了什么 ==")
	fmt.Printf("%-34s %10s %14s\n", "写法", "耗时 ms", "堆内存 MB")

	var s1 []item
	mb := heapBytes(func() any {
		s1 = appendItems(func(s []item, it item) []item { return append(s, it) })
		return s1
	})
	t1 := minOf(func() { appendItems(func(s []item, it item) []item { return append(s, it) }) })
	fmt.Printf("%-34s %10.2f %14.1f\n", "slice 从 nil 开始 append", float64(t1.Nanoseconds())/1e6, mb)

	var s2 []item
	mb = heapBytes(func() any {
		s2 = make([]item, 0, n)
		for i := 0; i < n; i++ {
			s2 = append(s2, item{i, i})
		}
		return s2
	})
	t2 := minOf(func() {
		s := make([]item, 0, n)
		for i := 0; i < n; i++ {
			s = append(s, item{i, i})
		}
	})
	fmt.Printf("%-34s %10.2f %14.1f\n", "slice make([]T, 0, n)", float64(t2.Nanoseconds())/1e6, mb)

	var m1 map[int]int
	mb = heapBytes(func() any {
		m1 = make(map[int]int)
		for i := 0; i < n; i++ {
			m1[i] = i
		}
		return m1
	})
	t3 := minOf(func() {
		m := make(map[int]int)
		for i := 0; i < n; i++ {
			m[i] = i
		}
	})
	fmt.Printf("%-34s %10.2f %14.1f\n", "map 从 nil 开始插入", float64(t3.Nanoseconds())/1e6, mb)

	var m2 map[int]int
	mb = heapBytes(func() any {
		m2 = make(map[int]int, n)
		for i := 0; i < n; i++ {
			m2[i] = i
		}
		return m2
	})
	t4 := minOf(func() {
		m := make(map[int]int, n)
		for i := 0; i < n; i++ {
			m[i] = i
		}
	})
	fmt.Printf("%-34s %10.2f %14.1f\n", "map make(map[int]int, n)", float64(t4.Nanoseconds())/1e6, mb)
	fmt.Printf("slice 提速 %.1f 倍；map 提速 %.2f 倍\n", float64(t1)/float64(t2), float64(t3)/float64(t4))
	fmt.Println()
}

// ---------- ④ 小表：map 还是线性扫 ----------

func smallNDemo() {
	fmt.Println("== ④ 1000 条路由表：建表 + 查询 ==")
	const m = 1000
	keys := make([]int, m)
	for i := range keys {
		keys[i] = i * 3
	}
	build := minOf(func() {
		mm := make(map[int]int, m)
		for _, k := range keys {
			mm[k] = k
		}
		_ = mm
	})
	query := minOf(func() {
		mm := make(map[int]int, m)
		for _, k := range keys {
			mm[k] = k
		}
		for _, k := range keys {
			if v, ok := mm[k]; !ok || v != k {
				panic("miss")
			}
		}
	})
	scan := minOf(func() {
		for _, k := range keys {
			for i := range keys {
				if keys[i] == k {
					break
				}
			}
		}
	})
	fmt.Printf("建 1000 条 map：%8.2f µs\n", float64(build.Nanoseconds())/1e3)
	fmt.Printf("建表 + 查 1000 次：%8.2f µs（含建表）\n", float64(query.Nanoseconds())/1e3)
	fmt.Printf("线性扫 1000 次：  %8.2f µs\n", float64(scan.Nanoseconds())/1e3)
	fmt.Println()
}

// ---------- ⑤ 跳表：有序结构里最好写的那个 ----------

const maxLevel = 16

type skNode struct {
	key  int
	next []*skNode // next[i] 是第 i 层的下一个节点
}

type skipList struct {
	head  *skNode
	level int // 当前最高层，从 1 开始
	p     float64
	rnd   *rand.Rand
}

func newSkipList(seed int64, p float64) *skipList {
	return &skipList{
		head:  &skNode{next: make([]*skNode, maxLevel)},
		level: 1,
		p:     p,
		rnd:   rand.New(rand.NewSource(seed)),
	}
}

// randomLevel 掷硬币：每多一层的概率是 p，所以平均层高是 1/(1-p)。
// p=0.25 → 平均 1.33 层，省内存；p=0.5 → 2 层，查找步数更少。
func (s *skipList) randomLevel() int {
	lvl := 1
	for lvl < maxLevel && s.rnd.Float64() < s.p {
		lvl++
	}
	return lvl
}

func (s *skipList) Insert(key int) {
	update := make([]*skNode, maxLevel)
	cur := s.head
	for i := s.level - 1; i >= 0; i-- {
		for cur.next[i] != nil && cur.next[i].key < key {
			cur = cur.next[i]
		}
		update[i] = cur
	}
	lvl := s.randomLevel()
	if lvl > s.level {
		for i := s.level; i < lvl; i++ {
			update[i] = s.head
		}
		s.level = lvl
	}
	nd := &skNode{key: key, next: make([]*skNode, lvl)}
	for i := 0; i < lvl; i++ {
		nd.next[i] = update[i].next[i]
		update[i].next[i] = nd
	}
}

// Search 返回是否命中，以及沿途比较了几个节点的 key、下落了几层。
// 比较次数只数 "真正读了 key 去比" 的次数，右移和 "比一下但没过去" 都算。
func (s *skipList) Search(key int) (bool, int, int) {
	cur := s.head
	steps, falls := 0, 0
	for i := s.level - 1; i >= 0; i-- {
		for {
			nxt := cur.next[i]
			if nxt == nil {
				break
			}
			steps++
			if nxt.key >= key {
				break
			}
			cur = nxt
		}
		falls++
	}
	cur = cur.next[0]
	return cur != nil && cur.key == key, steps, falls
}

// Layers 把每一层摊平，便于人工核对结构。
func (s *skipList) Layers() [][]int {
	out := make([][]int, s.level)
	for i := 0; i < s.level; i++ {
		for nd := s.head.next[i]; nd != nil; nd = nd.next[i] {
			out[i] = append(out[i], nd.key)
		}
	}
	return out
}

func skipListSmallDemo() {
	fmt.Println("== ⑤ 跳表（16 个 key，p=0.25）：结构与一次查找 ==")
	s := newSkipList(7, 0.25)
	for k := 1; k <= 16; k++ {
		s.Insert(k)
	}
	layers := s.Layers()
	for i := len(layers) - 1; i >= 0; i-- {
		fmt.Printf("L%-2d %v\n", i+1, layers[i])
	}
	hit, steps, falls := s.Search(11)
	fmt.Printf("查 11：命中=%v，比较 %d 次，下落 %d 层\n", hit, steps, falls)
	hit, steps, falls = s.Search(17)
	fmt.Printf("查 17：命中=%v，比较 %d 次，下落 %d 层\n", hit, steps, falls)
	fmt.Println()
}

func skipListLargeDemo() {
	fmt.Println("== ⑥ 100 万 key：跳表 vs map（查找 / 有序遍历）==")
	s := newSkipList(42, 0.25)
	mm := make(map[int]int, n)
	for i := 0; i < n; i++ {
		s.Insert(i)
		mm[i] = i
	}
	queries := make([]int, n)
	r := rand.New(rand.NewSource(1))
	for i := range queries {
		queries[i] = r.Intn(n)
	}
	var hit int
	ts := minOf(func() {
		c := 0
		for _, q := range queries {
			if ok, _, _ := s.Search(q); ok {
				c++
			}
		}
		hit = c
	})
	tm := minOf(func() {
		c := 0
		for _, q := range queries {
			if _, ok := mm[q]; ok {
				c++
			}
		}
		hit = c
	})
	fmt.Printf("查 100 万个 key：跳表 %6.1f ns/次，map %6.1f ns/次，map 快 %.1f 倍（命中 %d）\n",
		float64(ts.Nanoseconds())/n, float64(tm.Nanoseconds())/n, float64(ts)/float64(tm), hit)

	// 有序遍历：跳表顺着第 0 层走就是升序；map 只能取出 key 再排序。
	var sum int
	tr := minOf(func() {
		c := 0
		for nd := s.head.next[0]; nd != nil; nd = nd.next[0] {
			c += nd.key
		}
		sum = c
	})
	tmap := minOf(func() {
		ks := make([]int, 0, len(mm))
		for k := range mm {
			ks = append(ks, k)
		}
		sort.Ints(ks)
		c := 0
		for _, k := range ks {
			c += k
		}
		sum = c
	})
	fmt.Printf("按 key 升序读 100 万条：跳表 %6.2f ms，map+排序 %6.2f ms，跳表快 %.1f 倍（校验和 %d）\n\n",
		float64(tr.Nanoseconds())/1e6, float64(tmap.Nanoseconds())/1e6, float64(tmap)/float64(tr), sum)
}

func main() {
	fmt.Println("go1.27.1 darwin/arm64 / Apple M1")
	fmt.Println()
	memDemo()
	topKDemo()
	preallocDemo()
	smallNDemo()
	skipListSmallDemo()
	skipListLargeDemo()
}
