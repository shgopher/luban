package main

import (
	"fmt"
	"math"
)

const catalog = 1_000_000 // 可缓存对象总数 N

// zipfHead 把排名前 k 名的对象各自贡献的请求比例加起来（还没除以总和）。
// 第 i 名的请求比例设为 1/i^alpha，这就是 Zipf 分布。
func zipfHead(k int, alpha float64) float64 {
	sum := 0.0
	for i := 1; i <= k; i++ {
		sum += 1 / math.Pow(float64(i), alpha)
	}
	return sum
}

func hitRate(k int, alpha float64, total float64) float64 {
	return zipfHead(k, alpha) / total
}

func printRow(label string, k int, h float64) {
	fmt.Printf("%-12s %-12d %-12s %-14.0f\n", label, k, fmt.Sprintf("%.2f%%", h*100), (1-h)*1e6)
}

func main() {
	alpha := 1.0
	total := zipfHead(catalog, alpha)

	fmt.Println("== 手算小例子：4 个对象，alpha=1 ==")
	smallTotal := zipfHead(4, alpha)
	for k := 1; k <= 4; k++ {
		fmt.Printf("C=%d  H(C)=%.4f\n", k, hitRate(k, alpha, smallTotal))
	}

	fmt.Println("\n== 缓存比例 vs 命中率（N=1000000, alpha=1, 100 万 QPS）==")
	fmt.Printf("%-12s %-12s %-12s %-14s\n", "缓存比例", "对象数", "命中率", "回源QPS")
	for _, pct := range []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.2} {
		k := int(float64(catalog) * pct)
		printRow(fmt.Sprintf("%.1f%%", pct*100), k, hitRate(k, alpha, total))
	}

	fmt.Println("\n== 键的乘法效应 ==")
	variants := 1
	for d := 0; d < 4; d++ {
		variants *= 3
	}
	fmt.Printf("4 个维度 x 3 个取值 = %d 个变体；10 万 QPS 平摊后每变体 %.0f QPS\n",
		variants, 100000.0/float64(variants))

	fmt.Println("\n== 节点稀释（总容量固定为目录的 10% = 100000 对象）==")
	fmt.Printf("%-12s %-12s %-12s %-14s\n", "节点数 M", "每节点对象", "命中率", "回源QPS")
	for _, m := range []int{1, 10, 100, 1000, 10000} {
		k := 100000 / m
		printRow(fmt.Sprintf("M=%d", m), k, hitRate(k, alpha, total))
	}
}
