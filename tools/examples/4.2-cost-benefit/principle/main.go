// 4.2 原理版：把成本-收益分析的四笔账压成纯 Go 标准库，固定输入、可手算对拍。
// 对应正文「原理版」一节；go run main.go 即可复现全部输出。
package main

import (
	"fmt"
	"math"
)

func npv(flows []float64, rate float64) float64 {
	var total float64
	for t, cf := range flows {
		total += cf / math.Pow(1+rate, float64(t))
	}
	return total
}

// paybackMonths：现金流首次翻正时，给出去多少个月；cum 永不为正则返回 -1。
func paybackMonths(flows []float64) float64 {
	cum := flows[0]
	for t := 1; t < len(flows); t++ {
		prev := cum
		cum += flows[t]
		if cum >= 0 && flows[t] > 0 {
			return float64(t-1)*12 + (-prev/flows[t])*12
		}
	}
	return -1
}

func main() {
	// 账一：单位成本。月成本(元) ÷ (月请求量/1000) = 元/千次。
	fmt.Printf("A 单位成本 %.4f 元/千次\n", 10000.0/(200000000.0/1000.0))
	fmt.Printf("B 单位成本 %.4f 元/千次\n", 8000.0/(100000000.0/1000.0))

	// 账二：三年现金流。Y0 投入 40 万，Y1-Y3 每年净 +30 万。
	flows := []float64{-40, 30, 30, 30}
	fmt.Printf("NPV(10%%) = %.4f 万\n", npv(flows, 0.10))
	fmt.Printf("回收期   = %.1f 个月\n", paybackMonths(flows))

	// 账三：敏感性。收益与成本各动 ±30%，看 NPV 会不会翻负。
	for _, s := range []struct {
		name          string
		revenue, cost float64
	}{
		{"悲观", 42, 39}, {"中性", 60, 30}, {"乐观", 78, 21},
	} {
		f := []float64{-40, s.revenue - s.cost, s.revenue - s.cost, s.revenue - s.cost}
		fmt.Printf("%s NPV = %.4f 万\n", s.name, npv(f, 0.10))
	}

	// 账四：自建 vs 托管的交叉点。年固定 28 万 ÷ 12 ÷ 0.5 元/GB = 每月 GB。
	gb := 280000.0 / 12.0 / 0.5
	fmt.Printf("交叉点   = %.2f GB/月 = %.2f TiB/月(÷1024)\n", gb, gb/1024.0)
}
