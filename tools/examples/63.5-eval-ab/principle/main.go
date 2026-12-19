// 63.5 原理版：NDCG@K、A/B 样本量、偷看（peeking）对假阳性的影响。
// 只依赖 Go 标准库：go run main.go
package main

import (
	"fmt"
	"math"
	"math/rand"
)

// ndcg 计算 NDCG@k。
// rel[i] 是第 i 个位置上的相关性等级（3=非常相关，0=不相关）。
// 第 i 个位置（从 0 开始）折损为 1/log2(i+2)：第 1 位除以 log2(2)=1，不折损。
func ndcg(rel []float64, k int) float64 {
	dcg := 0.0
	for i := 0; i < k && i < len(rel); i++ {
		dcg += rel[i] / math.Log2(float64(i+2))
	}
	// 理想排序：把同一组相关性从大到小排
	ideal := append([]float64(nil), rel...)
	for i := 0; i < len(ideal); i++ {
		for j := i + 1; j < len(ideal); j++ {
			if ideal[j] > ideal[i] {
				ideal[i], ideal[j] = ideal[j], ideal[i]
			}
		}
	}
	idcg := 0.0
	for i := 0; i < k && i < len(ideal); i++ {
		idcg += ideal[i] / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

// sampleSizePerGroup 算两组比例检验每组需要的样本量。
// p=对照组基线转化率；mde=相对提升（0.05 表示从 2% 提到 2.1%）；
// zAlpha/zBeta 是正态分布分位数：95% 置信取 1.96，80% 功效取 0.84。
func sampleSizePerGroup(p, mde, zAlpha, zBeta float64) float64 {
	p2 := p * (1 + mde)
	delta := p2 - p
	return (zAlpha + zBeta) * (zAlpha + zBeta) *
		(p*(1-p) + p2*(1-p2)) / (delta * delta)
}

// twoPropP 返回两组比例差异的双尾 p 值（大样本正态近似）。
func twoPropP(x1, n1, x2, n2 float64) float64 {
	p1, p2 := x1/n1, x2/n2
	p := (x1 + x2) / (n1 + n2)
	se := math.Sqrt(p * (1 - p) * (1/n1 + 1/n2))
	if se == 0 {
		return 1
	}
	z := math.Abs(p1-p2) / se
	return math.Erfc(z / math.Sqrt2) // 标准正态双尾概率：2*(1-Φ(z))
}

func draw(r *rand.Rand, n int, p float64) float64 {
	c := 0
	for i := 0; i < n; i++ {
		if r.Float64() < p {
			c++
		}
	}
	return float64(c)
}

func main() {
	fmt.Println("=== NDCG@5：同一组相关性，三种排序 ===")
	rel := []float64{3, 2, 3, 0, 1, 2}
	good := []float64{3, 3, 2, 2, 1, 0}
	bad := []float64{0, 1, 3, 2, 3, 2}
	fmt.Printf("理想排序 NDCG = %.3f（基准 1.000）\n", ndcg(good, 5))
	fmt.Printf("次优排序 NDCG = %.3f\n", ndcg(rel, 5))
	fmt.Printf("糟糕排序 NDCG = %.3f\n", ndcg(bad, 5))

	fmt.Println("\n=== A/B 样本量：CTR 基线 2%，每组要多少人 ===")
	const p = 0.02
	const zAlpha = 1.96 // 95% 置信水平
	const zBeta = 0.84  // 80% 统计功效
	for _, mde := range []float64{0.01, 0.05, 0.10, 0.20} { // 相对提升
		delta := p * mde
		n := sampleSizePerGroup(p, mde, zAlpha, zBeta)
		fmt.Printf("相对提升 %4.0f%%（绝对 %.4f）→ 每组约 %.0f 人\n", mde*100, delta, n)
	}

	fmt.Println("\n=== 按流量算要跑多久（DAU=1,000,000）===")
	const dau = 1_000_000
	for _, mde := range []float64{0.05, 0.10} {
		n := sampleSizePerGroup(p, mde, zAlpha, zBeta)
		fullDays := n / (dau * 0.5)   // 全量流量：每组拿 50%
		tenDays := n / (dau * 0.05)   // 只开 10% 流量：每组拿 5%
		fmt.Printf("提升 %2.0f%%：每组 %.0f 人 → 全量约 %.1f 天；只分 10%% 流量约 %.1f 天\n",
			mde*100, n, fullDays, tenDays)
	}

	fmt.Println("\n=== A/A 实验（真实效应 0）：固定样本 vs 偷看 ===")
	const trials, nPerGroup = 2000, 20000
	r := rand.New(rand.NewSource(7))
	fixedSig := 0
	for t := 0; t < trials; t++ {
		x1, x2 := draw(r, nPerGroup, 0.10), draw(r, nPerGroup, 0.10)
		if twoPropP(x1, nPerGroup, x2, nPerGroup) < 0.05 {
			fixedSig++
		}
	}
	r = rand.New(rand.NewSource(7))
	peekSig := 0
	for t := 0; t < trials; t++ {
		var x1, x2 float64
		var n1, n2 float64
		stopped := false
		for look := 1; look <= 10; look++ {
			x1 += draw(r, nPerGroup/10, 0.10)
			x2 += draw(r, nPerGroup/10, 0.10)
			n1 += nPerGroup / 10
			n2 += nPerGroup / 10
			if twoPropP(x1, n1, x2, n2) < 0.05 {
				peekSig++
				stopped = true
				break
			}
		}
		if !stopped && twoPropP(x1, n1, x2, n2) < 0.05 {
			peekSig++
		}
	}
	fmt.Printf("固定样本只看一次：假阳性 %.1f%%\n", float64(fixedSig)/trials*100)
	fmt.Printf("每 10%% 偷看一次、显著就停：假阳性 %.1f%%（%.1f 倍）\n",
		float64(peekSig)/trials*100,
		float64(peekSig)/float64(fixedSig))
}