// 18.4 原理版：复制延迟 L -> 陈旧读概率、读己之写窗口 W、三种复制模式的写延迟。
// 固定种子，输出可复跑；L ~ 对数正态(median, sigma)，单位 ms。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const (
	n    = 200000
	seed = 20261214
)

func lag(r *rand.Rand, median, sigma float64) float64 {
	return math.Exp(math.Log(median) + sigma*r.NormFloat64())
}

func pct(sorted []float64, p float64) float64 {
	i := int(p * float64(len(sorted)))
	if i >= len(sorted) {
		i = len(sorted) - 1
	}
	return sorted[i]
}

func main() {
	r := rand.New(rand.NewSource(seed))

	// 固定延迟：读时刻在 [0,T] 均匀分布，L>Δ 就是陈旧读。
	stale := 0
	for i := 0; i < n; i++ {
		if 120.0 > r.Float64()*200.0 {
			stale++
		}
	}
	fmt.Printf("A 固定L=120ms T=200ms: 旧读 %d/%d = %.2f%%\n", stale, n, 100*float64(stale)/float64(n))

	// 有尾部的延迟：中位数同为 120ms，σ=0.8。
	xs := make([]float64, n)
	for i := range xs {
		xs[i] = lag(r, 120, 0.8)
	}
	for _, t := range []float64{200, 1000} {
		s := 0
		for _, l := range xs {
			if l > r.Float64()*t {
				s++
			}
		}
		fmt.Printf("B σ=0.8 T=%.0fms: 旧读 %.2f%%\n", t, 100*float64(s)/float64(n))
	}

	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	for _, eps := range []float64{0.05, 0.01, 0.001} {
		fmt.Printf("C 失败率%.1f%% -> W=%.0fms\n", eps*100, pct(sorted, 1-eps))
	}
	w := pct(sorted, 0.99)
	for _, rate := range []float64{0.1, 0.5, 2.0} {
		fmt.Printf("D 写速率%.1f/s 会话内读主比例 %.1f%%\n", rate, 100*(1-math.Exp(-rate*w/1000)))
	}

	// 三副本写延迟：半同步等最快副本回写，全同步等最慢副本回放。
	fmt.Println("E 三副本写延迟（中位数 / p50 / p99 / 200ms 旧读）")
	for _, median := range []float64{10, 100, 1000} {
		mins := make([]float64, 0, n)
		maxs := make([]float64, 0, n)
		s := 0
		for i := 0; i < n; i++ {
			a, b, c := lag(r, median, 0.8), lag(r, median, 0.8), lag(r, median, 0.8)
			mins = append(mins, math.Min(a, math.Min(b, c)))
			maxs = append(maxs, math.Max(a, math.Max(b, c)))
			if lag(r, median, 0.8) > 200 {
				s++
			}
		}
		sort.Float64s(mins)
		sort.Float64s(maxs)
		fmt.Printf("   L=%.0fms 异步 1.0/1.0/%.1f%% 半同步 %.1f/%.1f/%.1f%% 全同步 %.1f/%.1f/0.0%%\n",
			median, 100*float64(s)/float64(n),
			pct(mins, 0.5), pct(mins, 0.99), 100*float64(s)/float64(n),
			pct(maxs, 0.5), pct(maxs, 0.99))
	}

	// 尾部参数：同一中位数，σ 变了，窗口差几倍。
	xs2 := make([]float64, n)
	for i := range xs2 {
		xs2[i] = lag(r, 120, 0.35)
	}
	sort.Float64s(xs2)
	fmt.Printf("F σ=0.35 W(1%%)=%.0fms vs σ=0.8 W(1%%)=%.0fms\n", pct(xs2, 0.99), w)
}
