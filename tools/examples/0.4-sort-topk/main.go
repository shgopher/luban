package main

import (
	"container/heap"
	"fmt"
	"math/rand"
	"runtime"
	"slices"
	"sort"
	"time"
)

// bench：跑 reps 次取最快值。每次先重建数据（否则上一轮已排好序会让下一轮变快），
// 取最快而不是平均，是为了把系统抖动、GC、调度抢占这些噪声挡在结论之外。
func bench[T any](reps int, newData func() T, f func(T)) time.Duration {
	best := time.Duration(1<<62 - 1)
	for i := 0; i < reps; i++ {
		d := newData()
		t := time.Now()
		f(d)
		if el := time.Since(t); el < best {
			best = el
		}
	}
	return best
}

// allocMin：测 f 的堆分配字节数，取 reps 次最小值。
// TotalAlloc 单调累加、不受 GC 回收影响，所以差值就是这段时间新分配的总字节。
// prep 在测量窗口之外执行，用来重建输入（避免把「造数据」的分配算到 f 头上）；
// 取最小值是为了把运行时偶发的小分配（实测出现过 16 B）挡掉。
func allocMin(reps int, prep func(), f func()) uint64 {
	best := ^uint64(0)
	for i := 0; i < reps; i++ {
		if prep != nil {
			prep()
		}
		var a, b runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&a)
		f()
		runtime.ReadMemStats(&b)
		if d := b.TotalAlloc - a.TotalAlloc; d < best {
			best = d
		}
	}
	return best
}

func dur(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// ---------- Top-K 之一：k 大小的最小堆 ----------
type minHeap []int

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i] < h[j] }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(int)) }
func (h *minHeap) Pop() any          { o := *h; v := o[len(o)-1]; *h = o[:len(o)-1]; return v }

// topKHeap：堆顶是当前第 k 名。更大的元素来了就替掉堆顶并下滤。
// 只读输入、内存 O(k)、时间 O(n log k)，且每个元素通常只花一次比较。
func topKHeap(a []int, k int) []int {
	h := make(minHeap, k)
	copy(h, a[:k])
	heap.Init(&h)
	for _, v := range a[k:] {
		if v > h[0] {
			h[0] = v
			heap.Fix(&h, 0)
		}
	}
	out := slices.Clone(h)
	slices.Sort(out) // 堆内无序，输出前补一次 O(k log k)
	return out
}

// topKTrace：和 topKHeap 同一套逻辑，只多打每步的堆状态，
// 用来肉眼核对「堆顶 = 当前第 k 名」这个不变式。输入小到能手算。
func topKTrace(a []int, k int) {
	fmt.Printf("\n⑦ Top-K 逐步追踪：a = %v，k = %d\n", a, k)
	h := make(minHeap, k)
	copy(h, a[:k])
	heap.Init(&h)
	fmt.Printf("   ① 前 %d 个入堆 %v，堆化后 %v，堆顶 %d = 当前第 %d 名\n", k, a[:k], h, h[0], k)
	for _, v := range a[k:] {
		if v > h[0] {
			old := h[0]
			h[0] = v
			heap.Fix(&h, 0)
			fmt.Printf("   ② 读到 %d > 堆顶 %d → 换掉、下滤 → %v（新堆顶 %d）\n", v, old, h, h[0])
		} else {
			fmt.Printf("     读到 %d ≤ 堆顶 %d → 一次比较，跳过\n", v, h[0])
		}
	}
	out := slices.Clone(h)
	slices.Sort(out)
	fmt.Printf("   ③ 堆内是 %v，没有顺序；倒出来排一次才得到 %v\n", h, out)
}

// ---------- Top-K 之二：快选 ----------
// topKQuick：只把「第 k 大」放到最终位置，它右边就是前 k 大。
// 期望 O(n)，但必须改数组 —— 所以要么拷贝（内存放大），要么破坏调用方数据。
func topKQuick(a []int, k int) []int {
	b := slices.Clone(a)
	target := len(b) - k
	lo, hi := 0, len(b)-1
	for lo < hi {
		pivot := b[(lo+hi)/2]
		i, j := lo, hi
		for i <= j {
			for b[i] < pivot {
				i++
			}
			for b[j] > pivot {
				j--
			}
			if i <= j {
				b[i], b[j] = b[j], b[i]
				i++
				j--
			}
		}
		// 不变式：<=pivot 落在 [lo,j]，>=pivot 落在 [i,hi]
		if target <= j {
			hi = j
		} else if target >= i {
			lo = i
		} else {
			break
		}
	}
	out := b[len(b)-k:]
	slices.Sort(out)
	return out
}

// ---------- 窄值域：计数排序 ----------
// 原地版：先数每个值出现几次，再按下标把值写回去。零分配，时间 O(n+V)。
func countingSortAges(a []uint8) {
	var cnt [121]int // 值域 0..120，121 个桶
	for _, v := range a {
		cnt[v]++
	}
	i := 0
	for v := 0; v <= 120; v++ {
		for k := 0; k < cnt[v]; k++ {
			a[i] = uint8(v)
			i++
		}
	}
}

// ---------- 装不下内存：k 路归并（这里用内存块模拟磁盘块） ----------
func externalMerge(a []int64, chunk int) []int64 {
	var runs [][]int64
	for i := 0; i < len(a); i += chunk {
		run := slices.Clone(a[i:min(i+chunk, len(a))])
		slices.Sort(run) // 每块内部排序 = 生成一个有序 run
		runs = append(runs, run)
	}
	for len(runs) > 1 { // 两两归并，直到只剩一个 run
		var next [][]int64
		for i := 0; i < len(runs); i += 2 {
			if i+1 == len(runs) {
				next = append(next, runs[i])
				continue
			}
			next = append(next, mergeTwo(runs[i], runs[i+1]))
		}
		runs = next
	}
	return runs[0]
}

func mergeTwo(x, y []int64) []int64 {
	out := make([]int64, 0, len(x)+len(y))
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		if x[i] <= y[j] {
			out = append(out, x[i])
			i++
		} else {
			out = append(out, y[j])
			j++
		}
	}
	return append(append(out, x[i:]...), y[j:]...)
}

func main() {
	const n = 1_000_000
	rng := rand.New(rand.NewSource(42))
	base := make([]int, n)
	for i := range base {
		base[i] = rng.Intn(n)
	}
	fmt.Printf("环境 go1.27.1 darwin/arm64 · Apple M1 · GOMAXPROCS=%d\n", runtime.GOMAXPROCS(0))
	fmt.Printf("数据：%d 个 [0,%d) 随机 int，每项 7 次取最快值\n\n", n, n)

	// ① 三个排序入口
	cp := func() []int { return slices.Clone(base) }
	dSlice := bench(7, cp, func(x []int) { sort.Slice(x, func(i, j int) bool { return x[i] < x[j] }) })
	dSlices := bench(7, cp, func(x []int) { slices.Sort(x) })
	dClone := bench(7, func() []int { return base }, func(x []int) { _ = slices.Clone(x) })
	fmt.Printf("① 全排序 sort.Slice        %7.1f ms\n", dur(dSlice))
	fmt.Printf("   全排序 slices.Sort      %7.1f ms\n", dur(dSlices))
	fmt.Printf("   仅 slices.Clone(8MB)    %7.1f ms\n", dur(dClone))

	// ② Top-K：堆 vs 快选，k 从 100 到 10 万
	full := slices.Clone(base)
	slices.Sort(full)
	for _, k := range []int{100, 1_000, 10_000, 100_000} {
		dh := bench(7, cp, func(x []int) { topKHeap(x, k) })
		dq := bench(7, cp, func(x []int) { topKQuick(x, k) })
		fmt.Printf("   Top-%-6d 堆 %6.2f ms / 快选 %6.1f ms\n", k, dur(dh), dur(dq))
		if k == 100 {
			fmt.Printf("   → Top-100 堆是全排序的 1/%.0f\n", dur(dSlices)/dur(dh))
		}
	}
	want := full[n-100:]
	fmt.Printf("   对账：堆==全排序 %v，快选==全排序 %v\n",
		slices.Equal(topKHeap(base, 100), want), slices.Equal(topKQuick(base, 100), want))
	fmt.Printf("   单次分配：堆 %d B / 快选 %d B\n",
		allocMin(3, nil, func() { topKHeap(base, 100) }), allocMin(3, nil, func() { topKQuick(base, 100) }))

	// ③ 数据有序度对 pdqsort 的影响
	nearly := func() []int {
		x := slices.Clone(full)
		for i := 0; i < 100; i++ {
			a, b := rng.Intn(n), rng.Intn(n)
			x[a], x[b] = x[b], x[a]
		}
		return x
	}
	dNear := bench(7, nearly, func(x []int) { slices.Sort(x) })
	dSorted := bench(7, func() []int { return slices.Clone(full) }, func(x []int) { slices.Sort(x) })
	fmt.Printf("\n② slices.Sort：随机 %5.1f ms / 近似有序 %5.2f ms / 已排序 %5.2f ms\n",
		dur(dSlices), dur(dNear), dur(dSorted))

	// ④ 1e7 个窄值域整数：计数排序 vs 比较排序
	const m = 10_000_000
	r2 := rand.New(rand.NewSource(7))
	freshAges := func() []uint8 { // 每次都造一份新的乱序数据：计数排序不吃有序度，比较排序吃
		x := make([]uint8, m)
		for i := range x {
			x[i] = uint8(r2.Intn(121))
		}
		return x
	}
	dCnt := bench(5, freshAges, countingSortAges)
	dCmp := bench(5, freshAges, func(x []uint8) { slices.Sort(x) })
	fmt.Printf("③ 1e7 个年龄[0,120]（原地）：计数 %5.1f ms / 比较 %6.1f ms（%.1f×）\n", dur(dCnt), dur(dCmp), float64(dCmp)/float64(dCnt))

	// ⑤ 稳定性代价
	type rec struct{ key, seq int32 }
	mk := func() []rec {
		x := make([]rec, n)
		r3 := rand.New(rand.NewSource(9))
		for i := range x {
			x[i] = rec{int32(r3.Intn(1000)), int32(i)}
		}
		return x
	}
	byKey := func(a, b rec) int { return int(a.key) - int(b.key) }
	dU := bench(3, mk, func(x []rec) { slices.SortFunc(x, byKey) })
	dS := bench(3, mk, func(x []rec) { slices.SortStableFunc(x, byKey) })
	dSS := bench(3, mk, func(x []rec) { sort.SliceStable(x, func(i, j int) bool { return x[i].key < x[j].key }) })
	fmt.Printf("④ 1e6 条(key 1000 种)：不稳定 %5.1f ms / 稳定 %5.1f ms（%.1f×）/ SliceStable %5.1f ms（%.1f×）\n",
		dur(dU), dur(dS), float64(dS)/float64(dU), dur(dSS), float64(dSS)/float64(dU))
	var recs []rec
	fmt.Printf("   稳定排序额外分配 %d B（原地 symMerge，不申请临时数组）\n",
		allocMin(5, func() { recs = mk() }, func() { slices.SortStableFunc(recs, byKey) }))

	// ⑥ 外部排序：1e7 个 int64 切成 20 块再归并
	const total = 10_000_000
	big := make([]int64, total)
	r4 := rand.New(rand.NewSource(11))
	for i := range big {
		big[i] = r4.Int63()
	}
	dIn := bench(5, func() []int64 { return slices.Clone(big) }, func(x []int64) { slices.Sort(x) })
	dExt := bench(5, func() []int64 { return big }, func(x []int64) { externalMerge(x, 500_000) })
	out := externalMerge(big, 500_000)
	fmt.Printf("⑤ 1e7 个 int64（%.0f MB）：单次全排序 %4.0f ms / 20 块+归并 %4.0f ms（纯内存，未计磁盘 IO）\n",
		float64(total*8)/1e6, dur(dIn), dur(dExt))
	fmt.Printf("   归并结果有序 %v，长度 %d\n", slices.IsSorted(out), len(out))

	// ⑥ 去重：sort+Compact vs map
	dSort := bench(7, cp, func(x []int) { slices.Sort(x); _ = slices.Compact(x) })
	dMap := bench(7, func() []int { return base }, func(x []int) {
		seen := make(map[int]struct{}, n)
		for _, v := range x {
			seen[v] = struct{}{}
		}
	})
	fmt.Printf("⑥ 1e6 个 int 去重：sort+Compact %5.1f ms / %d B  vs  map %5.1f ms / %d B（结果 %d 个）\n",
		dur(dSort), allocMin(3, nil, func() { x := slices.Clone(base); slices.Sort(x); _ = slices.Compact(x) }),
		dur(dMap), allocMin(3, nil, func() {
			seen := make(map[int]struct{}, n)
			for _, v := range base {
				seen[v] = struct{}{}
			}
		}), len(slices.Compact(full)))

	// ⑦ 小数据追踪：每一步的堆状态，能对着手算核对
	topKTrace([]int{5, 3, 8, 1, 9, 2, 7}, 3)

	// ⑧⑨ 五种经典排序：小数组长什么样、不同 n 下差多少
	classicDemo()
	classicBench()
}
