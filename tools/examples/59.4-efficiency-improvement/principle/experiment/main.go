package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// 改动前 14 次部署（A 组）与改动后 14 次部署（B 组）的前置时间，单位小时。
// 种子固定为 10：同一份代码每次跑出同一组样例，便于对账（换种子数字会变，见正文说明）。
// 用对数正态造样例：中位数 46h → 37h（真实效应 −20%），sigma=0.55 表示长尾。
func sample(r *rand.Rand, med, sigma float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = med * math.Exp(r.NormFloat64()*sigma)
	}
	return out
}

func median(x []float64) float64 {
	c := append([]float64(nil), x...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

func mean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

func main() {
	r := rand.New(rand.NewSource(10))
	A := sample(r, 46, 0.55, 14) // 改动前
	B := sample(r, 37, 0.55, 14) // 改动后
	obs := median(A) - median(B)

	// ① 置换检验：把 28 个值随机打乱再切成两组 14+14，看「纯运气」有多大机会造出 ≥ 观察到的差
	pool := append(append([]float64(nil), A...), B...)
	extreme := 0
	for i := 0; i < 20000; i++ {
		r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		if math.Abs(median(pool[:14])-median(pool[14:])) >= math.Abs(obs) {
			extreme++
		}
	}
	p := float64(extreme) / 20000

	// ② Bootstrap：从每组有放回地抽 14 个，重复 20000 次，看中位数差的 95% 落在哪
	boot := make([]float64, 20000)
	for i := range boot {
		ra, rb := make([]float64, 14), make([]float64, 14)
		for j := 0; j < 14; j++ {
			ra[j], rb[j] = A[r.Intn(14)], B[r.Intn(14)]
		}
		boot[i] = median(ra) - median(rb)
	}
	sort.Float64s(boot)
	lo, hi := boot[500], boot[19499]

	fmt.Printf("A 组（改动前）中位 %.1fh，B 组（改动后）中位 %.1fh\n", median(A), median(B))
	fmt.Printf("B 组中位数比 A 低 %.1fh（%.0f%%）；均值低 %.1fh（%.0f%%）\n",
		obs, obs/median(A)*100, mean(A)-mean(B), (1-mean(B)/mean(A))*100)
	fmt.Printf("置换检验 p = %.3f（20000 次重排）；Bootstrap 95%% 区间 [%.1f, %.1f] 小时\n", p, lo, hi)
	if p < 0.05 && lo > 0 {
		fmt.Println("结论：显著")
	} else {
		fmt.Println("结论：不显著——不能排除运气")
	}
	// ③ 每组需要多少样本：正态近似 2×(1.96+0.84)² ≈ 16，再乘 (σ/效应)²
	fmt.Println("每组所需样本量（相对波动 0.55，双侧 α=0.05，power=0.8）：")
	for _, eff := range []float64{0.30, 0.20, 0.10} {
		n := int(math.Ceil(16 * math.Pow(0.55/eff, 2)))
		fmt.Printf("  检测 %.0f%% 的改善：n ≈ %d 次部署/组（每周 10 次部署 → 约 %.0f 周）\n", eff*100, n, float64(n)/10)
	}
}
