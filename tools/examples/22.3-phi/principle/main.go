package main

import (
	"fmt"
	"math"
)

// 标准正态上尾 Q(z)=P(Z>z)，算「正常节点隔这么久才来心跳」的概率
func upperTail(z float64) float64 { return 0.5 * math.Erfc(z/math.Sqrt2) }

func phi(t, mu, sigma float64) float64 {
	p := upperTail((t - mu) / sigma)
	if p <= 0 {
		return 400 // 只对显示封顶，不参与阈值比较
	}
	return -math.Log10(p)
}

// φ 随 t 单调增，二分反解判定时刻
func timeAtPhi(target, mu, sigma float64) float64 {
	lo, hi := 0.0, mu+40*sigma
	for i := 0; i < 100; i++ {
		mid := (lo + hi) / 2
		if phi(mid, mu, sigma) < target {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

func main() {
	xs := []float64{480, 520, 490, 530, 500, 510, 470, 540}
	var sum, ss float64
	for _, x := range xs {
		sum += x
	}
	mu := sum / float64(len(xs))
	for _, x := range xs {
		ss += (x - mu) * (x - mu)
	}
	sigma := math.Sqrt(ss / float64(len(xs)-1))

	fmt.Printf("样本 %v → μ=%.1fms σ=%.1fms\n", xs, mu, sigma)
	for _, t := range []float64{500, 750, 1000, 1200, 1600} {
		z := (t - mu) / sigma
		fmt.Printf("t=%.0fms z=%.3f Q(z)=%.4g φ=%.2f\n", t, z, upperTail(z), phi(t, mu, sigma))
	}
	for _, target := range []float64{3, 8, 12} {
		fmt.Printf("φ=%.0f → t=%.1fms\n", target, timeAtPhi(target, mu, sigma))
	}
}
