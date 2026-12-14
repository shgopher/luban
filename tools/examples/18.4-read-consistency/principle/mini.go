// 正文的最小仿真：固定延迟、尾部延迟、兜底窗口、读主比例（含 σ 对照）。
// 与 main.go 的前四节同一随机序列，输出见 ../raw-mini.txt。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const n = 200000

func lag(r *rand.Rand, median, sigma float64) float64 {
	return math.Exp(math.Log(median) + sigma*r.NormFloat64())
}

func main() {
	r := rand.New(rand.NewSource(20261214))
	stale := 0
	for i := 0; i < n; i++ {
		if 120.0 > r.Float64()*200.0 {
			stale++
		}
	}
	fmt.Printf("A 固定L=120ms T=200ms: %.2f%%\n", 100*float64(stale)/n)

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
		fmt.Printf("B σ=0.8 T=%.0fms: %.2f%%\n", t, 100*float64(s)/n)
	}
	sort.Float64s(xs)
	w := xs[int(0.99*float64(n))]
	fmt.Printf("C W(1%%)=%.0fms W(0.1%%)=%.0fms\n", w, xs[int(0.999*float64(n))])
	for _, rate := range []float64{0.1, 0.5, 2.0} {
		fmt.Printf("D 写速率%.1f/s 读主 %.1f%%\n", rate, 100*(1-math.Exp(-rate*w/1000)))
	}
	xs2 := make([]float64, n)
	for i := range xs2 {
		xs2[i] = lag(r, 120, 0.35)
	}
	sort.Float64s(xs2)
	fmt.Printf("F σ=0.35 W(1%%)=%.0fms\n", xs2[int(0.99*float64(n))])
}
