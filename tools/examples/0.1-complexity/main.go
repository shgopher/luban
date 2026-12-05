package main

import (
	"fmt"
	"runtime"
	"sort"
	"time"
)

// linear 是 O(n)：每个元素只读一次后累加。
func linear(a []int) int64 {
	var s int64
	for _, v := range a {
		s += int64(v)
	}
	return s
}

// quadratic 是 O(n²)：两两比较，比较次数固定为 n(n-1)/2。
// 不用排序来对比，因为排序是 O(n log n)，看不出平方的增长曲线。
func quadratic(a []int) int64 {
	var c int64
	for i := 0; i < len(a); i++ {
		ai := a[i] // 提到内层循环外：让比较发生在寄存器里，不重复读内存
		for j := i + 1; j < len(a); j++ {
			if ai < a[j] {
				c++
			}
		}
	}
	return c
}

func build(n int) []int {
	a := make([]int, n)
	for i := range a {
		a[i] = (i * 2654435761) & 0xffff
	}
	return a
}

// nsPerOp 返回 f 单次调用的纳秒数。
// 两件事让它抗噪：① 把 f 连续跑 batch 次再除，计时器的几十纳秒开销被摊掉；
// ② batch 按实测动态加倍到单批 ≥2 ms，一次中断只污染一批，取 5 批的最小值。
// 直接给单次调用计时，在负载 2.0 的机器上会测出 3 倍的假差距。
func nsPerOp(f func()) float64 {
	batch := 1
	for {
		t0 := time.Now()
		for i := 0; i < batch; i++ {
			f()
		}
		if time.Since(t0) >= 2*time.Millisecond {
			break
		}
		batch *= 2
	}
	best := time.Duration(1 << 62)
	for i := 0; i < 5; i++ {
		t0 := time.Now()
		for j := 0; j < batch; j++ {
			f()
		}
		if d := time.Since(t0); d < best {
			best = d
		}
	}
	return float64(best.Nanoseconds()) / float64(batch)
}

// capJumps 返回每次扩容的 (触发时的 len, 旧 cap, 新 cap)。
func capJumps(n int) [][3]int {
	var s []int
	var out [][3]int
	for i := 0; i < n; i++ {
		if len(s) == cap(s) {
			old := cap(s)
			s = append(s, i)
			out = append(out, [3]int{old, old, cap(s)})
			continue
		}
		s = append(s, i)
	}
	return out
}

// copyCost 统计「不预分配」追加 n 个元素时，总共有多少个元素被复制过。
func copyCost(n int) (copied int64, finalCap int) {
	var s []int
	for i := 0; i < n; i++ {
		if len(s) == cap(s) {
			copied += int64(len(s))
		}
		s = append(s, i)
	}
	return copied, cap(s)
}

func main() {
	_, _ = linear(build(1000)), quadratic(build(1000)) // 预热：让代码页与堆先热起来
	fmt.Printf("%s %s/%s\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	fmt.Println("== ① O(n) vs O(n²)：同机、同数据、取多次运行的最小值 ==")
	fmt.Printf("%8s %12s %15s %10s %9s %9s\n",
		"n", "linear_ns", "quadratic_ns", "q/l", "线性增长", "平方增长")
	var prevL, prevQ float64
	for _, n := range []int{1000, 10000, 100000} {
		a := build(n)
		tl := nsPerOp(func() { sinkI = linear(a) })
		tq := nsPerOp(func() { sinkI = quadratic(a) })
		gl, gq := "-", "-"
		if prevL > 0 {
			gl = fmt.Sprintf("%.1fx", tl/prevL)
			gq = fmt.Sprintf("%.1fx", tq/prevQ)
		}
		fmt.Printf("%8d %12.0f %15.0f %10.0f %9s %9s\n", n, tl, tq, tq/tl, gl, gq)
		prevL, prevQ = tl, tq
	}

	fmt.Println("\n== ② append 扩容：n=1200 时的 cap 跳变 ==")
	for i, p := range capJumps(1200) {
		factor := "首次分配"
		if p[1] > 0 {
			factor = fmt.Sprintf("%.2f 倍", float64(p[2])/float64(p[1]))
		}
		fmt.Printf("第 %2d 次扩容：len=%-4d cap %4d → %-5d %s\n", i+1, p[0], p[1], p[2], factor)
	}

	fmt.Println("\n== ③ 不预分配追加 n 个元素：累计复制量 ==")
	fmt.Printf("%10s %14s %14s %10s\n", "n", "累计复制元素", "均摊复制/元素", "最终 cap")
	for _, n := range []int{1000, 100000, 1000000} {
		copied, c := copyCost(n)
		fmt.Printf("%10d %14d %14.2f %10d\n", n, copied, float64(copied)/float64(n), c)
	}

	fmt.Println("\n== ④ 均摊 vs 单次最坏：在满容量点上 append 一次 ==")
	ds := make([]time.Duration, 0, 12)
	var newCap int
	for r := 0; r < 12; r++ {
		// len == cap，下一次 append 必须扩容：分配新数组 + 拷 1055744 个 int
		s := make([]int, 1055744)
		t0 := time.Now()
		s = append(s, 1)
		ds = append(ds, time.Since(t0))
		newCap = cap(s)
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	fmt.Printf("12 次扩容：最小 %.3f ms，中位 %.3f ms，最大 %.3f ms（每次拷 1055744 个元素 = 8.4 MB），新 cap=%d\n",
		float64(ds[0].Nanoseconds())/1e6,
		float64(ds[len(ds)/2].Nanoseconds())/1e6,
		float64(ds[len(ds)-1].Nanoseconds())/1e6,
		newCap)

	fmt.Println("\n== ⑤ 64 MB 数组：顺序读 vs 独立随机读 ==")
	const m = 1 << 23 // 8M 个 int64 = 64 MB，超出 L2
	a := build(m)
	tSeq := nsPerOp(func() { sinkI = linear(a) })
	idx := make([]int, 1<<20)
	x := uint32(1)
	for i := range idx {
		x = x*1664525 + 1013904223
		idx[i] = int(x>>8) & (m - 1)
	}
	tRand := nsPerOp(func() {
		var s int64
		for _, j := range idx {
			s += int64(a[j])
		}
		sinkI = s
	}) / float64(1<<20) // 一次调用读 1M 个，摊成每读一次
	seqNS := tSeq / float64(m)
	randNS := tRand
	fmt.Printf("顺序读 8M 个 int64：%.2f ns/元素（整块 %.2f ms）\n", seqNS, tSeq/1e6)
	fmt.Printf("独立随机读 1M 次：%.2f ns/次（是顺序读的 %.1f 倍）\n", randNS, randNS/seqNS)
}

// sinkI 防止编译器把整段计算优化掉。
var sinkI int64
