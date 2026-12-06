package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"slices"
	"time"
)

func main() {
	fmt.Printf("环境 go1.27.1 darwin/arm64 · Apple M1 · GOMAXPROCS=%d\n", runtime.GOMAXPROCS(0))

	graphDemos()
	greedyDPDemos()
	backtrackDemos()
}

// graphDemos 对应正文「可运行实测：Kahn + Dijkstra + 1e6 条边」的 ①–④。
func graphDemos() {
	// ① 一个小 DAG：0→1, 0→2, 1→3, 2→3, 3→4, 2→4
	edges := [][2]int32{{0, 1}, {0, 2}, {1, 3}, {2, 3}, {3, 4}, {2, 4}}
	from := make([]int32, len(edges))
	to := make([]int32, len(edges))
	for i, e := range edges {
		from[i], to[i] = e[0], e[1]
	}
	g := buildCSR(5, from, to)
	indeg := make([]int32, 5)
	for _, e := range edges {
		indeg[e[1]]++
	}
	fmt.Printf("\n① Kahn 拓扑排序（DAG：0→1, 0→2, 1→3, 2→3, 3→4, 2→4）\n")
	fmt.Printf("   入度 %v → 拓扑序 %v\n", indeg, kahn(5, g, indeg))

	// 加一条 4→2 制造环，看 Kahn 如何暴露它
	cyc := [][2]int32{{0, 1}, {0, 2}, {1, 3}, {2, 3}, {3, 4}, {2, 4}, {4, 2}}
	f2 := make([]int32, len(cyc))
	t2 := make([]int32, len(cyc))
	for i, e := range cyc {
		f2[i], t2[i] = e[0], e[1]
	}
	g2 := buildCSR(5, f2, t2)
	in2 := make([]int32, 5)
	for _, e := range cyc {
		in2[e[1]]++
	}
	ord := kahn(5, g2, in2)
	fmt.Printf("   加一条 4→2（形成 2→3→4→2）后：输出 %d 个节点（%v），少于 5 个即检测到环\n", len(ord), ord)

	// ② Dijkstra：0→1(4), 0→2(1), 2→1(2), 1→3(1), 2→3(5), 3→4(3)
	wg := make([][]item, 5)
	add := func(u, v int32, w int64) { wg[u] = append(wg[u], item{v, w}) }
	add(0, 1, 4)
	add(0, 2, 1)
	add(2, 1, 2)
	add(1, 3, 1)
	add(2, 3, 5)
	add(3, 4, 3)
	fmt.Printf("\n② Dijkstra 从 0 出发（边权 0→1:4, 0→2:1, 2→1:2, 1→3:1, 2→3:5, 3→4:3）\n")
	fmt.Printf("   距离 %v\n", dijkstra(5, wg, 0))

	// ③ 负权反例：Dijkstra 出堆时把节点 1 的 2 当成最终值，用它算出 3=3；
	// 之后节点 1 虽被改回 1，节点 3 却再也不会重算。
	wg2 := make([][]item, 4)
	wg2[0] = append(wg2[0], item{1, 2}, item{2, 5})
	wg2[2] = append(wg2[2], item{1, -4})
	wg2[1] = append(wg2[1], item{3, 1})
	bad := dijkstra(4, wg2, 0)
	bf, neg := bellmanFord(4, [][3]int64{{0, 1, 2}, {0, 2, 5}, {2, 1, -4}, {1, 3, 1}}, 0)
	_, negCycle := bellmanFord(2, [][3]int64{{0, 1, 1}, {1, 0, -2}}, 0)
	fmt.Printf("\n③ 负权反例（0→1:2, 0→2:5, 2→1:-4, 1→3:1）\n")
	fmt.Printf("   Dijkstra %v，Bellman-Ford %v（节点 3 应为 2），负环 %v\n", bad, bf, neg)
	fmt.Printf("   负环检测（0→1:1, 1→0:-2）：Bellman-Ford 报负环 %v\n", negCycle)
	fmt.Printf("   对账：负权图上 Dijkstra 与 Bellman-Ford 结果不同 %v\n", !slices.Equal(bad, bf))

	// ④ 1e5 点 / 1e6 边：邻接表内存 + BFS 耗时
	const (
		V = 100_000
		E = 1_000_000
	)
	rng := rand.New(rand.NewSource(1))
	ff := make([]int32, E)
	tt := make([]int32, E)
	for i := 0; i < E; i++ {
		ff[i] = int32(rng.Intn(V))
		tt[i] = int32(rng.Intn(V))
	}
	var m1, m2 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m1)
	big := buildCSR(V, ff, tt)
	runtime.ReadMemStats(&m2)
	d := bfsTime(big, V, 0, 9)
	fmt.Printf("\n④ V=%d、E=%d 的随机有向图\n", V, E)
	fmt.Printf("   CSR 持久占用 %.2f MB（offsets %.2f MB + to %.2f MB），建表期间共分配 %.1f MB\n",
		float64(len(big.offsets)+len(big.to))*4/1e6,
		float64(len(big.offsets))*4/1e6, float64(len(big.to))*4/1e6,
		float64(m2.TotalAlloc-m1.TotalAlloc)/1e6)
	fmt.Printf("   BFS 一次 %.2f ms\n", float64(d.Microseconds())/1000)

	// 带权版本：[][]item 会多出 24 B/节点的切片头，正好量出两种存法的差
	wgBig := make([][]item, V)
	for i := 0; i < E; i++ {
		wgBig[ff[i]] = append(wgBig[ff[i]], item{tt[i], int64(rng.Intn(1000) + 1)})
	}
	t0 := time.Now()
	distBig := dijkstra(V, wgBig, 0)
	dj := time.Since(t0)
	var reach int
	for _, x := range distBig {
		if x < 1<<59 {
			reach++
		}
	}
	fmt.Printf("   Dijkstra（堆）一次 %.1f ms，可达 %d 个节点\n", float64(dj.Microseconds())/1000, reach)
	fmt.Printf("   对照：不用堆、每次线性扫最小值的写法是 O(V²)=%.0e 次比较\n", float64(int64(V)*int64(V)))
	fmt.Printf("   同规模邻接矩阵：V²=%d 个格子，按 bool 存 %.0f GB，按 bitmap 存 %.2f GB\n",
		int64(V)*int64(V), float64(int64(V)*int64(V))/1e9, float64(int64(V)*int64(V))/8/1e9)
	fmt.Printf("   稠密图反例：V=1e5 时完全图有 %.0f 亿条边\n", float64(int64(V)*int64(V-1)/2)/1e8)
}

// greedyDPDemos 对应正文「可运行实测 A：贪心与 DP」，在本包里编号 ⑤–⑧。
func greedyDPDemos() {
	// ⑤ 贪心失效的最小反例
	w := []int{10, 20, 30}
	v := []int{60, 100, 120}
	g, o := greedyKnap(w, v, 50), knapDP(w, v, 50)
	fmt.Printf("\n⑤ 容量 50，物品 (重量,价值)=(10,60) (20,100) (30,120)，v/w 分别为 6/5/4\n")
	fmt.Printf("   贪心拿 %d，DP 拿 %d（差 %.0f%%）\n",
		g, o, 100*float64(o-g)/float64(o))
	fmt.Printf("   对账：同一实例贪心拿 %d ≤ DP 拿 %d %v\n", g, o, g <= o)

	// ⑥ 随机实例上量：贪心到底差多少
	rng := rand.New(rand.NewSource(2026))
	fmt.Printf("\n⑥ 每组 500 个随机实例，贪心相对 DP 的差距\n")
	fmt.Printf("   %-6s %-8s %-14s %s\n", "件数", "容量", "平均少拿", "最差少拿")
	for _, c := range []struct{ n, cap, wmax int }{
		{20, 100, 60}, {30, 150, 60}, {60, 400, 60}, {100, 200, 100}, {500, 800, 100},
	} {
		var sumGap, maxGap float64
		for t := 0; t < 500; t++ {
			ww := make([]int, c.n)
			vv := make([]int, c.n)
			for i := range ww {
				ww[i] = 1 + rng.Intn(c.wmax)
				vv[i] = 1 + rng.Intn(c.wmax)
			}
			g, o := greedyKnap(ww, vv, c.cap), knapDP(ww, vv, c.cap)
			gap := 100 * float64(o-g) / float64(o)
			sumGap += gap
			if gap > maxGap {
				maxGap = gap
			}
		}
		fmt.Printf("   %-6d %-8d %6.2f%%        %.1f%%\n", c.n, c.cap, sumGap/500, maxGap)
	}

	// ⑦ DP 的命门是状态数：件数 × 容量。同一份数据顺便量贪心，把两者的差距摊开
	fmt.Printf("\n⑦ 0/1 背包：DP 的状态数与耗时\n")
	for _, cs := range []struct{ n, c int }{{200, 10_000}, {1000, 1_000_000}} {
		ww := make([]int, cs.n)
		vv := make([]int, cs.n)
		for i := 0; i < cs.n; i++ {
			ww[i] = 1 + rng.Intn(1000)
			vv[i] = 1 + rng.Intn(1000)
		}
		dD := bench(1, func() { knapDP(ww, vv, cs.c) })
		dG := bench(7, func() { greedyKnap(ww, vv, cs.c) })
		fmt.Printf("   n=%-5d 容量=%-8d 状态数 %.1e，DP %6.1f ms / 贪心 %6.3f ms，最优值 %d\n",
			cs.n, cs.c, float64(cs.n)*float64(cs.c), dur(dD), dur(dG), knapDP(ww, vv, cs.c))
	}

	// ⑧ 区间调度：同一个问题，三种贪心键
	fmt.Printf("\n⑧ 1000 个随机实例（每例 20 个区间），最大不重叠区间数\n")
	best, byStart, byShort := 0, 0, 0
	for t := 0; t < 1000; t++ {
		x := make([]iv, 20)
		for i := range x {
			s := rng.Intn(100)
			x[i] = iv{s, s + 1 + rng.Intn(20)}
		}
		best += maxNonOverlap(x, func(a iv) int { return a.e })
		byStart += maxNonOverlap(x, func(a iv) int { return a.s })
		byShort += maxNonOverlap(x, func(a iv) int { return a.e - a.s })
	}
	fmt.Printf("   按结束最早 %.2f / 按开始最早 %.2f / 按区间最短 %.2f\n",
		float64(best)/1000, float64(byStart)/1000, float64(byShort)/1000)
}

// backtrackDemos 对应正文「可运行实测 B：剪枝与分治」，在本包里编号 ⑨–⑩。
func backtrackDemos() {
	// ⑨ 剪枝砍掉多少：节点数只由剪枝策略决定，样本间无噪声
	fmt.Printf("\n⑨ N 皇后：剪枝 vs 只在叶子校验（节点数确定，耗时单次）\n")
	fmt.Printf("   %-4s %12s %14s %10s %12s %s\n", "N", "剪枝节点数", "不剪枝叶数", "剪枝耗时", "不剪枝耗时", "解数")
	solsMatch := true
	for _, N := range []int{8, 9, 10, 11, 12} {
		t0 := time.Now()
		np, sp := queensPruned(N)
		dp := time.Since(t0)
		t1 := time.Now()
		nl, sn := queensNaive(N)
		dn := time.Since(t1)
		solsMatch = solsMatch && sp == sn
		fmt.Printf("   %-4d %12d %14d %8.2fms %9.2fms %6d\n", N, np, nl, dur(dp), dur(dn), sp)
	}
	t0 := time.Now()
	np, sp := queensPruned(13)
	fmt.Printf("   %-4d %12d %14s %8.2fms %9s %6d\n", 13, np, "6227020800", dur(time.Since(t0)), "算不完", sp)
	fmt.Printf("   对账：剪枝与不剪枝解数相等 %v（N=8..12）\n", solsMatch)

	// ⑩ 分治 → 并行：加速比被什么卡住
	fmt.Printf("\n⑩ 分片求和（9 次取最快，已预热）\n")
	for _, sz := range []int{2_000_000, 20_000_000} {
		big := make([]int64, sz)
		for i := range big {
			big[i] = int64(i % 1000)
		}
		d1 := bench(9, func() { sumSerial(big) })
		same := sumParallel(big, 8) == sumSerial(big)
		fmt.Printf("   %d 个 int64（%2.0f MB）单协程 %5.2f ms", sz, float64(sz*8)/1e6, dur(d1))
		for _, p := range []int{2, 4, 8} {
			sumParallel(big, p) // 预热：先付掉首次调度的钱
			dp := bench(9, func() { sumParallel(big, p) })
			fmt.Printf(" / %d 片 %.2f×", p, float64(d1)/float64(dp))
		}
		fmt.Printf("（与单线程结果一致 %v）\n", same)
		fmt.Printf("   对账：分片求和 == 串行求和 %v（%d 个）\n", same, sz)
	}
}

// dur 把 Duration 换成毫秒，打印统一用这个单位。
func dur(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// bench 跑 reps 次取最快值，把系统抖动挡在结论外
func bench(reps int, f func()) time.Duration {
	best := time.Duration(1<<62 - 1)
	for i := 0; i < reps; i++ {
		t := time.Now()
		f()
		if el := time.Since(t); el < best {
			best = el
		}
	}
	return best
}
