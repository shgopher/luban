package main

import (
	"fmt"
	"math"
)

// 生产账的边界：把人力单价当作变量，看「托管最省」的结论什么时候翻盘、
// 「约 8 台等效资源」的规模门槛怎么跟着移动。参数与 39-cost-models/tco 保持一致。
const (
	months     = 36
	annualRate = 0.08
	resource   = 3*2400 + 3*500 // 3 台 8C32G + 3TB SSD 的月资源费
	selfOne    = 30500.0
	manOne     = 40000.0
	selfFTE    = 0.5
	manFTE     = 0.1
	tool       = 800.0
	risk       = 4167.0
	perSelf    = 2400.0 + 500.0
	perMan     = 1.8 * perSelf
)

func annuity() float64 {
	r := annualRate / 12
	return (1 - math.Pow(1+r, -float64(months))) / r
}

func main() {
	af := annuity()
	// TCO 差 = 一次性差 + 年金系数 × 每月固定差；每月固定差只随人力单价 s 变。
	fixedDiff := (resource - 1.8*resource) + risk // 工具费两边相同，已抵消
	salaryBreak := (-fixedDiff + (manOne-selfOne)/af) / (selfFTE - manFTE)

	fmt.Printf("36 个月年金现值系数 %.4f；人力单价临界值 ≈ %.0f 元/月\n", af, salaryBreak)
	fmt.Printf("%-12s %14s %14s %14s %s\n", "人力单价/月", "自建三年TCO", "托管三年TCO", "差额(自建-托管)", "更省")
	for _, s := range []float64{0, 7000, 7727, 17500, 35000, 52500} {
		selfM := resource + selfFTE*s + tool + risk
		manM := 1.8*resource + manFTE*s + tool
		selfTCO := selfOne + af*selfM
		manTCO := manOne + af*manM
		pick := "自建"
		if manTCO < selfTCO {
			pick = "托管"
		}
		fmt.Printf("%-12.0f %14.0f %14.0f %+14.0f %s\n", s, selfTCO, manTCO, selfTCO-manTCO, pick)
	}

	amort := (selfOne - manOne) / af // 一次性差额摊进每个月
	fmt.Println("\n规模门槛（自建与托管月成本相等的台数）：")
	for _, s := range []float64{0, 7000, 17500, 35000, 52500} {
		selfFixed := selfFTE*s + tool + risk
		manFixed := manFTE*s + tool
		be := (manFixed - selfFixed + amort) / (perSelf - perMan)
		fmt.Printf("人力单价 %-6.0f → 约 %.1f 台等效资源\n", s, be)
	}
}
