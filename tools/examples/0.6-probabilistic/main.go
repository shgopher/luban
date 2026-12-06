package main

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"slices"
	"sort"
	"time"
)

// mix：一个够快够散的整数混合器，替代字符串哈希，方便直接对 uint64 键做实验。
func mix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func main() {
	fmt.Printf("环境 %s %s/%s · Apple M1 · GOMAXPROCS=%d\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))

	br := runBloomBits()
	fmt.Println()
	runBloomCorrectness(br)
	fmt.Println()
	runCMS()
	fmt.Println()
	runHLLSmall()
	fmt.Println()
	runHLLMemory()
	fmt.Println()
	runHLLBillion()
	fmt.Println()
	runReservoir()
}

// bloomRun：① 里 bits/key=9.6 那一组的结果，留给 ② 做正确性验证和假阳性示例。
type bloomRun struct {
	f       *bloom
	k       uint32
	fpCount int
	firstFP uint64
	hasFP   bool
}

// ① bits/key 对假阳性率的影响。
func runBloomBits() *bloomRun {
	const n = 1_000_000
	fmt.Println("① 布隆过滤器：bits/key 对假阳性率的影响（n=1,000,000，另查 1,000,000 个未插入 key）")
	fmt.Println("   理论 FP = (1-e^(-kn/m))^k，k = round(ln2·m/n)，double hashing：h1+i*h2")
	fmt.Printf("   %-8s %12s %12s %4s %10s %10s %10s\n",
		"bits/key", "m(bits)", "内存(B)", "k", "假阳性数", "实测FP", "理论FP")

	var keep *bloomRun
	for _, bpk := range []float64{4.8, 7.2, 9.6, 14.4} {
		m := uint64(float64(n) * bpk)
		m = (m + 63) / 64 * 64 // []uint64 按字分配，位数取 64 的倍数
		k := uint32(math.Round(math.Ln2 * float64(m) / float64(n)))

		f := newBloom(m, k)
		for i := 0; i < n; i++ {
			f.add(uint64(i))
		}

		fpCount := 0
		var firstFP uint64
		hasFP := false
		for i := 0; i < n; i++ {
			q := uint64(n + i) // 与插入集合不相交
			if f.has(q) {
				fpCount++
				if !hasFP {
					firstFP, hasFP = q, true
				}
			}
		}

		actual := 100 * float64(fpCount) / float64(n)
		theory := 100 * math.Pow(1-math.Exp(-float64(k)*float64(n)/float64(m)), float64(k))
		fmt.Printf("   %-8.1f %12d %12d %4d %10d %9.3f%% %9.3f%%\n",
			bpk, m, f.memoryBytes(), k, fpCount, actual, theory)

		if bpk == 9.6 {
			keep = &bloomRun{f: f, k: k, fpCount: fpCount, firstFP: firstFP, hasFP: hasFP}
		}
	}
	return keep
}

// ② 正确性：复用 ① 里 bits/key=9.6 的过滤器，回查全部已插入 key；
// 并把它查询端遇到的第一个假阳性 key 打出来。
func runBloomCorrectness(r *bloomRun) {
	const n = 1_000_000
	falseNeg := 0
	for i := 0; i < n; i++ {
		if !r.f.has(uint64(i)) {
			falseNeg++
		}
	}

	fmt.Println("② 布隆正确性：已插入 key 零假阴性；并给出一个真实的假阳性 key")
	fmt.Printf("   bits/key=9.6，k=%d：回查 %d 个已插入 key，假阴性 %d 个\n", r.k, n, falseNeg)
	fmt.Printf("   对账：全部已插入 key 返回 true = %v\n", falseNeg == 0)
	if r.hasFP {
		fmt.Printf("   未插入 key 中第一个假阳性：key=%d（从未 Add，但它的 %d 个位都被别的 key 置成了 1）\n",
			r.firstFP, r.k)
	} else {
		fmt.Println("   未插入 key 中没有出现假阳性（本条实验应重跑）")
	}
}

// ③ Count-Min Sketch：Zipf 流上的重击者，只高估、不低估。
func runCMS() {
	const (
		keys   = 5000
		events = 1_000_000
	)
	cum := make([]float64, keys)
	sum := 0.0
	for i := 0; i < keys; i++ {
		sum += 1 / float64(i+1) // Zipf(1)：第 i 名的频次 ∝ 1/(i+1)
		cum[i] = sum
	}

	rng := rand.New(rand.NewSource(1))
	truth := make([]uint32, keys)
	sk := newCMS(4, 2048)
	for i := 0; i < events; i++ {
		idx := sort.SearchFloat64s(cum, rng.Float64()*sum)
		truth[idx]++
		sk.add(uint64(idx))
	}

	order := make([]int, keys)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return int(truth[b]) - int(truth[a]) })

	fmt.Printf("③ CMS d=4 w=2048（%d B，ε≈%.4f，δ≈%.1f%%），%d 个 key / %d 次事件\n",
		4*2048*4, math.E/2048, 100*math.Exp(-4), keys, events)
	fmt.Printf("   %-6s %10s %10s %8s\n", "key", "真实次数", "CMS 估计", "高估")
	for _, k := range order[:5] {
		e := sk.estimate(uint64(k))
		fmt.Printf("   %-6d %10d %10d %7.1f%%\n",
			k, truth[k], e, 100*float64(e-truth[k])/float64(truth[k]))
	}

	var maxAbs uint32
	for k := 0; k < keys; k++ {
		if e := sk.estimate(uint64(k)); e > truth[k] && e-truth[k] > maxAbs {
			maxAbs = e - truth[k]
		}
	}
	fmt.Printf("   全部 %d 个 key 的最大绝对高估 %d（ε·N = %.0f）\n",
		keys, maxAbs, math.E/2048*events)
}

// ④ HLL 小基数修正：原始估计、线性计数修正、20 次平均绝对误差。
func runHLLSmall() {
	const p = 14
	h0 := newHLL(p, 0)
	fmt.Printf("④ HLL p=14（%d 桶，6 bit 打包 %d B）\n", h0.m, h0.memoryBytes())
	fmt.Printf("   %-10s %10s %10s %10s %12s\n",
		"真实基数", "原始估计", "修正后", "单次误差", "20次平均绝对误差")
	for _, n := range []int{100, 1_000, 10_000, 100_000, 1_000_000, 10_000_000} {
		var raw, est0 float64
		sumAbs := 0.0
		for t := 0; t < 20; t++ {
			h := newHLL(p, uint64(t)*0x9e3779b97f4a7c15)
			for i := 0; i < n; i++ {
				h.add(uint64(i))
			}
			if t == 0 {
				raw, est0 = h.raw(), h.estimate()
			}
			sumAbs += math.Abs(h.estimate()-float64(n)) / float64(n)
		}
		fmt.Printf("   %-10d %10.0f %10.0f %9.2f%% %11.2f%%\n",
			n, raw, est0, 100*(est0-float64(n))/float64(n), 100*sumAbs/20)
	}
}

// ⑤ HLL 内存换精度：误差 ∝ 1/√桶数，和基数无关。
func runHLLMemory() {
	fmt.Println("⑤ 100 万基数，改桶数（理论误差 = 1.04/√m）")
	fmt.Printf("   %-6s %-8s %-10s %-14s %s\n", "p", "桶数", "内存(6bit)", "20次平均绝对误差", "理论误差")
	for _, p := range []uint32{10, 11, 12, 14, 16} {
		const n = 1_000_000
		sumAbs := 0.0
		for t := 0; t < 20; t++ {
			h := newHLL(p, uint64(t)*0x9e3779b97f4a7c15+1)
			for i := 0; i < n; i++ {
				h.add(uint64(i))
			}
			sumAbs += math.Abs(h.estimate()-float64(n)) / float64(n)
		}
		h := newHLL(p, 0)
		fmt.Printf("   %-6d %-8d %-10d %13.2f%% %10.2f%%\n",
			p, h.m, h.memoryBytes(), 100*sumAbs/20, 100*1.04/math.Sqrt(float64(h.m)))
	}
}

// ⑥ 十亿基数：固定内存；再用两个 5e8 的分片做一次寄存器 max 合并。
func runHLLBillion() {
	const huge = 1_000_000_000
	fmt.Println("⑥ 10 亿条去重 ID：内存固定，误差只由桶数决定")
	fmt.Printf("   %-4s %-8s %-14s %-10s %s\n", "p", "内存", "估计值", "误差", "耗时")

	estimates := make(map[uint32]float64)
	for _, p := range []uint32{11, 14, 16} {
		h := newHLL(p, 0xdeadbeef)
		t0 := time.Now()
		for i := 0; i < huge; i++ {
			h.add(uint64(i))
		}
		d := time.Since(t0)
		e := h.estimate()
		estimates[p] = e
		fmt.Printf("   %-4d %-8d %-14.0f %8.2f%% %7.2fs\n",
			p, h.memoryBytes(), e, 100*(e-float64(huge))/float64(huge), d.Seconds())
	}

	fmt.Println("   分片合并（p=14，每片 5e8 条，寄存器逐桶取 max）：")
	a := newHLL(14, 0xdeadbeef)
	for i := 0; i < huge/2; i++ {
		a.add(uint64(i))
	}
	b := newHLL(14, 0xdeadbeef)
	for i := huge / 2; i < huge; i++ {
		b.add(uint64(i))
	}
	ea, eb := a.estimate(), b.estimate()
	a.merge(b)
	em := a.estimate()
	fmt.Printf("   分片 A 估计 %.0f，分片 B 估计 %.0f\n", ea, eb)
	fmt.Printf("   合并估计 %.0f，合并误差 %+.2f%%（真实 1e9）\n",
		em, 100*(em-float64(huge))/float64(huge))
	fmt.Printf("   对账：合并估计 == 单流 p=14 估计 = %v\n", em == estimates[14])
}

// ⑦ 蓄水池采样：10 万次试验看每个位置被选中的频率；对照「直接取前 k 个」。
func runReservoir() {
	const (
		N      = 1000
		k      = 10
		trials = 100_000
	)
	stream := make([]int, N)
	for i := range stream {
		stream[i] = i
	}

	hit := make([]int, N)
	rng := rand.New(rand.NewSource(7))
	t0 := time.Now()
	for t := 0; t < trials; t++ {
		for _, v := range reservoir(rng, stream, k) {
			hit[v]++
		}
	}
	lo, hi := hit[0], hit[0]
	for _, v := range hit {
		lo, hi = min(lo, v), max(hi, v)
	}
	want := float64(trials*k) / N
	sd := math.Sqrt(float64(trials) * (float64(k) / N) * (1 - float64(k)/N))
	maxDev := math.Max(math.Abs(float64(lo)-want), math.Abs(float64(hi)-want)) / sd

	// 对照不是印出来的常数，而是真的把「取前 k 个」跑 10 万次并统计。
	firstKHits0 := 0
	for t := 0; t < trials; t++ {
		for _, v := range stream[:k] {
			if v == 0 {
				firstKHits0++
			}
		}
	}

	fmt.Printf("⑦ 蓄水池 N=%d k=%d，%d 次试验（%.1fs）\n", N, k, trials, time.Since(t0).Seconds())
	fmt.Printf("   期望每元素被选中 %.0f 次，理论 σ=%.1f；实测 %d~%d 次，偏离最多 %.1fσ\n",
		want, sd, lo, hi, maxDev)
	fmt.Printf("   正确蓄水池里元素 0：入选 %d 次（期望 %.0f，占比 %.2f%%）\n",
		hit[0], want, 100*float64(hit[0])/float64(trials))
	fmt.Printf("   对照「取前 %d 个」：元素 0 被选中 %d 次（%.0f%%）\n",
		k, firstKHits0, 100*float64(firstKHits0)/float64(trials))
}
