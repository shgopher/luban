package main

import (
	"fmt"
	"math"
	"math/rand"
)

// 拉普拉斯机制：真值 + 噪声。计数查询的敏感度 Δ=1，噪声尺度 b=Δ/ε。
// ε 越小越私密，b 越大；固定随机种子，便于正文手算与输出逐项对账。
func laplace(r *rand.Rand, b float64) float64 {
	u := r.Float64() - 0.5 // 落在 (-0.5, 0.5)
	return -b * math.Copysign(math.Log(1-2*math.Abs(u)), u)
}

func main() {
	const truth = 3000.0
	r := rand.New(rand.NewSource(42))

	fmt.Println("【一】单次查询：ε 越小，噪声越大（Δ=1，b=1/ε）")
	fmt.Printf("%-6s %8s %14s %12s\n", "ε", "b", "95%上界", "发布结果")
	for _, eps := range []float64{0.1, 1, 10} {
		b := 1 / eps
		bound := b * math.Log(20) // P(|噪声| > b·ln20) = 0.05
		fmt.Printf("%-6.2f %8.1f %14.1f %12.0f\n", eps, b, bound, truth+laplace(r, b))
	}

	fmt.Println("\n【二】重复查询：噪声按 1/√k 收敛，预算按 k 累加")
	fmt.Printf("%-8s %10s %12s\n", "次数k", "累计ε", "均值标准差")
	for _, k := range []int{10, 100, 1000} {
		eps := 0.1
		sd := math.Sqrt2/eps / math.Sqrt(float64(k)) // √2·b/√k
		fmt.Printf("%-8d %10.1f %12.2f\n", k, eps*float64(k), sd)
	}
}
