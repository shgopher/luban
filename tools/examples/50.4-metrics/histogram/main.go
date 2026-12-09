// 原理层：不装 Prometheus、不写 YAML，只用 40 行看清两个事实——
// ① 分位数不可加，两个实例的 P99 取平均是错的；② 桶边界决定分位数的精度。
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// Prometheus 的 Histogram 在内存里就是「累积桶计数」：
// 每个桶记 <= 该边界的样本数，最后一个桶是 +Inf。
type hist struct {
	bounds []float64
	counts []float64 // len(bounds)+1，最后一个是 +Inf
}

func newHist(ratio, start, max float64) *hist {
	h := &hist{}
	for b := start; b <= max; b *= ratio {
		h.bounds = append(h.bounds, b)
	}
	h.counts = make([]float64, len(h.bounds)+1)
	return h
}

func (h *hist) observe(v float64) {
	h.counts[sort.SearchFloat64s(h.bounds, v)]++ // 第一个 >= v 的桶
}

// 与 Prometheus histogram_quantile 同样的算法：找到命中的桶，在桶内线性插值。
func (h *hist) quantile(q float64) float64 {
	total := 0.0
	for _, c := range h.counts {
		total += c
	}
	rank, acc := q*total, 0.0
	for i, c := range h.counts {
		acc += c
		if acc < rank {
			continue
		}
		if i == len(h.bounds) {
			return h.bounds[i-1] // +Inf 桶只能报下界
		}
		lo := 0.0
		if i > 0 {
			lo = h.bounds[i-1]
		}
		hi := h.bounds[i]
		return hi - ((acc-rank)/c)*(hi-lo) // 假设桶内均匀分布
	}
	return math.Inf(1)
}

func exact(p []float64, q float64) float64 {
	s := append([]float64(nil), p...)
	sort.Float64s(s)
	return s[int(q*float64(len(s)))-1]
}

func main() {
	r := rand.New(rand.NewSource(42))
	// A：99% 命中缓存 8ms，1% 回源 120ms
	// B：98% 命中缓存 8ms，2% 回源 300ms
	var a, b []float64
	for i := 0; i < 100000; i++ {
		va, vb := 0.008+r.Float64()*0.0002, 0.008+r.Float64()*0.0002
		if r.Float64() < 0.01 {
			va = 0.120
		}
		if r.Float64() < 0.02 {
			vb = 0.300
		}
		a, b = append(a, va), append(b, vb)
	}
	all := append(append([]float64(nil), a...), b...)
	truth := exact(all, 0.99) * 1000

	fmt.Printf("两个实例各 10 万请求；合并后真实 P99 = %.0fms\n\n", truth)
	fmt.Println("| 桶粒度 | A 的 P99 | B 的 P99 | 两个 P99 取平均 | 桶合并后 P99 | 误差 |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, c := range []struct {
		name  string
		ratio float64
	}{{"×1.2", 1.2}, {"×2.5", 2.5}} {
		ha, hb := newHist(c.ratio, 0.005, 10), newHist(c.ratio, 0.005, 10)
		for i := range a {
			ha.observe(a[i])
			hb.observe(b[i])
		}
		merged := &hist{bounds: ha.bounds, counts: make([]float64, len(ha.counts))}
		for i := range merged.counts {
			merged.counts[i] = ha.counts[i] + hb.counts[i]
		}
		avg := (ha.quantile(0.99) + hb.quantile(0.99)) / 2 * 1000
		got := merged.quantile(0.99) * 1000
		fmt.Printf("| %s（%d 桶） | %.0fms | %.0fms | %.0fms | %.0fms | %+.0f%% |\n",
			c.name, len(ha.bounds), ha.quantile(0.99)*1000, hb.quantile(0.99)*1000, avg, got,
			(got-truth)/truth*100)
	}

	// 平均值如何掩盖长尾
	mean := 0.999*5 + 0.001*2000
	fmt.Printf("\n99.9%% 请求 5ms、0.1%% 请求 2000ms：平均值 %.1fms（看起来健康），P99.9 = 2000ms\n", mean)
}
