// 43.7 原理版：一个真的会跑的单层时间轮
//
// 三段实验：
//
//	1) 虚拟时钟：10000 个定时器、延迟 1–3600 秒，分别在 1s / 10s / 60s 三种槽宽下跑完，
//	   统计“到期时刻 → 实际触发时刻”的误差，以及每个槽里堆了多少个任务
//	2) 真实时钟：槽宽 20ms、200 个定时器、延迟 0.5–3 秒，看误差是不是等于一个 tick
//	3) 插入成本：时间轮 O(1) vs 最小堆 O(log n)，用 testing.Benchmark 量 ns/op
//
// go run ./principle          三段全跑（约 5 秒）
// go run ./principle -only 1  只跑第一段
package main

import (
	"container/heap"
	"flag"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// ---------- 时间轮本体（这一段就是正文里的 26 行）----------

// task 是挂在槽上的一个定时器；同一槽的任务用单链表串起来
type task struct {
	due  time.Duration // 到期时刻（从基准时间起算）
	fn   func()
	next *task
}

// wheel 是单层时间轮：n 个槽，每格代表 slot 这么久，指针 advance 一次走一格
type wheel struct {
	slot   time.Duration
	n      int
	slots  []*task
	cursor int
}

func newWheel(slot time.Duration, n int) *wheel {
	return &wheel{slot: slot, n: n, slots: make([]*task, n)}
}

// add 是全部秘密所在：算一个槽号，挂到槽的链表头上，O(1)，与任务总数无关
func (w *wheel) add(t *task, now time.Duration) {
	d := t.due - now // 还有多久到期
	// 槽号必须向上取整：d=0.96s、槽宽 1s 时它该在“下一格”到期；
	// 用 d/slot 向下取整会落进当前格，而指针刚走过这一格，要等整整一圈才轮到它。
	steps := int((d + w.slot - 1) / w.slot)
	idx := (w.cursor + steps) % w.n
	t.next = w.slots[idx]
	w.slots[idx] = t
}

// advance 走一格：把这一格上的整串任务摘下来，一起触发
func (w *wheel) advance() []*task {
	w.cursor = (w.cursor + 1) % w.n
	head := w.slots[w.cursor]
	w.slots[w.cursor] = nil
	var out []*task
	for t := head; t != nil; t = t.next {
		out = append(out, t)
	}
	return out
}

// ---------- 第一段：虚拟时钟，三种槽宽 ----------

func experimentVirtual() {
	const (
		nTimers = 10000
		maxDue  = 3600 * time.Second
	)
	r := rand.New(rand.NewSource(42))
	dues := make([]time.Duration, nTimers)
	for i := range dues {
		dues[i] = time.Duration(1+r.Int63n(int64(maxDue)))
	}

	fmt.Printf("== 1. 虚拟时钟：%d 个定时器，延迟 1–3600 秒 ==\n", nTimers)
	fmt.Printf("%-10s %-8s %-14s %-14s %-12s\n", "槽宽", "槽数", "平均误差", "最大误差", "最挤的槽")

	for _, slot := range []time.Duration{time.Second, 10 * time.Second, 60 * time.Second} {
		n := int(maxDue / slot) // 覆盖一小时需要的槽数
		w := newWheel(slot, n)

		type firedAt struct{ due, at time.Duration }
		var fired []firedAt
		busiest := 0
		for i := range dues {
			w.add(&task{due: dues[i]}, 0)
		}
		for _, h := range w.slots { // 数一下每个槽里挂了多少个任务
			c := 0
			for t := h; t != nil; t = t.next {
				c++
			}
			if c > busiest {
				busiest = c
			}
		}

		// 指针一格一格走，走到哪格就触发哪格上的全部任务
		now := time.Duration(0)
		for now < maxDue+2*slot {
			for _, t := range w.advance() {
				fired = append(fired, firedAt{due: t.due, at: now + slot})
			}
			now += slot
		}

		// 误差 = 实际触发 - 到期；同一槽的任务误差相同（这就是“精度=槽宽”）
		sum, maxErr := 0.0, 0.0
		for _, f := range fired {
			e := (f.at - f.due).Seconds()
			sum += e
			if e > maxErr {
				maxErr = e
			}
		}
		fmt.Printf("%-10s %-8d %-14s %-14s %-12s\n", slot, n,
			fmt.Sprintf("%.2fs", sum/float64(len(fired))), fmt.Sprintf("%.2fs", maxErr),
			fmt.Sprintf("%d 个", busiest))
	}
	fmt.Println("读法：误差只由槽宽决定，与定时器数量无关；最挤的槽说明“同一格一起触发”。")
}

// ---------- 第二段：真实时钟，看误差是不是正好一个 tick ----------

func experimentRealTime() {
	const (
		slot = 20 * time.Millisecond
		n    = 300 // 覆盖 6 秒
	)
	r := rand.New(rand.NewSource(7))
	base := time.Now()
	w := newWheel(slot, n)

	type rec struct {
		due, fired time.Time
	}
	var recs []rec
	got := make(chan rec, 200)

	for i := 0; i < 200; i++ {
		d := 500*time.Millisecond + time.Duration(r.Int63n(int64(2500*time.Millisecond)))
		t := &task{due: d, fn: func() { got <- rec{due: base.Add(d), fired: time.Now()} }}
		w.add(t, time.Since(base))
	}

	// 真实时钟驱动：每 20ms 走一格
	ticker := time.NewTicker(slot)
	defer ticker.Stop()
	deadline := time.After(4 * time.Second)
loop:
	for {
		select {
		case <-ticker.C:
			for _, t := range w.advance() {
				t.fn() // 走完这一格，格上所有任务一起触发
			}
		case r := <-got:
			recs = append(recs, r)
			if len(recs) == 200 {
				break loop
			}
		case <-deadline:
			break loop
		}
	}

	sum, maxErr := 0.0, 0.0
	for _, r := range recs {
		e := r.fired.Sub(r.due).Seconds()
		if e < 0 {
			e = 0
		}
		sum += e
		if e > maxErr {
			maxErr = e
		}
	}
	fmt.Printf("\n== 2. 真实时钟：槽宽 20ms，200 个定时器，延迟 0.5–3 秒 ==\n")
	fmt.Printf("触发 %d 条：平均误差 %.1fms，最大误差 %.1fms（一个 tick = %s）\n",
		len(recs), sum/float64(len(recs))*1000, maxErr*1000, slot)
}

// ---------- 第三段：插入成本，时间轮 O(1) vs 最小堆 O(log n) ----------

// 最小堆：Go 标准库的 container/heap，元素按到期时刻排序
type heapQ []time.Duration

func (h heapQ) Len() int            { return len(h) }
func (h heapQ) Less(i, j int) bool  { return h[i] < h[j] }
func (h heapQ) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *heapQ) Push(x any)         { *h = append(*h, x.(time.Duration)) }
func (h *heapQ) Pop() any           { old := *h; n := len(old); x := old[n-1]; *h = old[:n-1]; return x }

func experimentBench() {
	fmt.Println("\n== 3. 插入成本（ns/op，越小越好）==")
	fmt.Printf("%-12s %-14s %-14s\n", "已有定时器", "时间轮插入", "最小堆插入")

	for _, size := range []int{10000, 1000000} {
		// 时间轮：固定 3600 槽，插入只算槽号 + 头插
		w := newWheel(time.Second, 3600)
		for i := 0; i < size; i++ {
			w.add(&task{due: time.Duration(i%3600) * time.Second}, 0)
		}
		rb := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				w.add(&task{due: time.Duration(i%3600) * time.Second}, 0)
			}
		})

		// 最小堆：先填 size 个，再测“继续插入”的成本（log n 的那一项）
		h := make(heapQ, 0, size)
		for i := 0; i < size; i++ {
			heap.Push(&h, time.Duration(i)*time.Second)
		}
		hb := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				heap.Push(&h, time.Duration(i)*time.Second)
				heap.Pop(&h)
			}
		})

		fmt.Printf("%-12d %-14s %-14s\n", size,
			fmt.Sprintf("%.0f ns", float64(rb.NsPerOp())),
			fmt.Sprintf("%.0f ns", float64(hb.NsPerOp())))
	}
	fmt.Println("堆那一列是 push+pop 一组；两者都受机器影响，看的是“随规模变化”的趋势。")
}

func main() {
	only := flag.Int("only", 0, "只跑第几段（1/2/3），0 表示全跑")
	flag.Parse()

	if *only == 0 || *only == 1 {
		experimentVirtual()
	}
	if *only == 0 || *only == 2 {
		experimentRealTime()
	}
	if *only == 0 || *only == 3 {
		experimentBench()
	}
}
