// 原理版 1：采样误差到底有多大。
//
// 不用装任何组件，go run 即可。它回答两个问题：
//  1. 30 秒 CPU profile（100Hz）对 1% 的函数能给出多宽的置信区间？
//  2. 两个函数差 1 个百分点，凭一次采样能不能下结论？
package main

import (
	"fmt"
	"math"
	"math/rand"
)

// 100Hz 采样 d 秒得到 n 个样本；函数真实占比 p，命中数 ~ Binomial(n,p)。
// 用正态近似（n·p ≥ 5 时够用）算 95% 置信区间。
func ci(n int, p float64) (exp, lo, hi float64) {
	exp = float64(n) * p
	sigma := math.Sqrt(float64(n) * p * (1 - p))
	lo = math.Max(0, (exp-1.96*sigma)/float64(n)*100)
	hi = math.Min(100, (exp+1.96*sigma)/float64(n)*100)
	return exp, lo, hi
}

// 两个独立采样之间的“最小可分辨差距”（2σ，约 95% 把握），单位：百分点。
func minGap(n int, p float64) float64 {
	return 2 * math.Sqrt(2*p*(1-p)/float64(n)) * 100
}

func main() {
	fmt.Println("## 1. 一段采样能给出多宽的区间（100Hz）")
	fmt.Println()
	fmt.Println("| 采样时长 | 样本数 | 真实占比 | 期望命中 | 95% 置信区间 | 相对误差 |")
	fmt.Println("|---|---|---|---|---|---|")
	for _, secs := range []int{10, 30, 300} {
		n := secs * 100
		for _, p := range []float64{0.5, 0.1, 0.01, 0.001} {
			exp, lo, hi := ci(n, p)
			fmt.Printf("| %ds | %d | %.1f%% | %.0f | %.2f%%–%.2f%% | ±%.0f%% |\n",
				secs, n, p*100, exp, lo, hi, (hi-lo)/2/(p*100)*100)
		}
	}

	fmt.Println()
	fmt.Println("## 2. 两个热点差多少才不是噪声（2σ 判据，百分点）")
	fmt.Println()
	fmt.Println("| 采样时长 | 占比 50% 的函数 | 占比 10% 的函数 | 占比 1% 的函数 |")
	fmt.Println("|---|---|---|---|")
	for _, secs := range []int{10, 30, 300} {
		n := secs * 100
		fmt.Printf("| %ds | ±%.1f | ±%.1f | ±%.1f |\n", secs, minGap(n, .5), minGap(n, .1), minGap(n, .01))
	}

	fmt.Println()
	fmt.Println("## 3. 蒙特卡洛验证：同样的 3000 个样本，A 比 B 高多少才可信")
	fmt.Println()
	rng := rand.New(rand.NewSource(42))
	n := 3000
	fmt.Println("| 真实占比 A / B | 差距 | A 观测占比 > B 的实验比例（2 万次） | 能不能下结论 |")
	fmt.Println("|---|---|---|---|")
	for _, c := range []struct{ a, b float64 }{{0.11, 0.10}, {0.12, 0.10}, {0.15, 0.10}} {
		hit := 0
		trials := 20000
		for i := 0; i < trials; i++ {
			a, b := 0, 0
			for j := 0; j < n; j++ {
				if rng.Float64() < c.a {
					a++
				}
				if rng.Float64() < c.b {
					b++
				}
			}
			if a > b {
				hit++
			}
		}
		ratio := float64(hit) / float64(trials) * 100
		verdict := "不能"
		if ratio >= 95 {
			verdict = "能"
		}
		fmt.Printf("| %.0f%% / %.0f%% | %.0f 个百分点 | %.1f%% | %s |\n",
			c.a*100, c.b*100, (c.a-c.b)*100, ratio, verdict)
	}
}
