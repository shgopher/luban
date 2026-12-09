// 50.7 SLO 与错误预算：原理层计算器。
//
// 它只做四件事，全部是可手算的四则运算：
//  1. 由 SLO 算出 30 天错误预算（秒、每周、每年、每天）；
//  2. 由燃烧率算出「还能烧多久」「1 小时消耗多少预算」；
//  3. 由「窗口 + 允许消耗的预算比例」反推多窗口告警的燃烧率系数；
//  4. 由一次具体故障（时长 + 错误率）算它吃掉多少预算。
//
// 跑法：go run ./budget
package main

import (
	"fmt"
	"math"
	"time"
)

const (
	windowSec = 30 * 24 * 3600.0 // 滚动 30 天，单位秒
	windowH   = 30 * 24.0        // 滚动 30 天，单位小时
)

func d(sec float64) string {
	return (time.Duration(sec) * time.Second).Round(time.Second).String()
}

func main() {
	fmt.Println("| SLO | 30 天预算 | 折合每周 | 折合每年 | 每天可用时长 |")
	fmt.Println("|---|---|---|---|---|")
	for _, slo := range []float64{99, 99.5, 99.9, 99.95, 99.99} {
		b := math.Round((1 - slo/100) * windowSec)
		fmt.Printf("| %.2f%% | %s | %s | %s | %s |\n", slo, d(b), d(b*7/30), d(b*365/30), d(b/30))
	}

	const slo = 0.999
	budget := (1 - slo) * windowSec
	fmt.Printf("\nSLO 99.9%%：30 天预算 %.0f 秒 = %s\n\n", budget, d(budget))

	fmt.Println("| 燃烧率 BR | 对应错误率 | 预算烧完需要 | 1 小时消耗的预算 |")
	fmt.Println("|---|---|---|---|")
	for _, br := range []float64{1, 2, 6, 14.4, 36, 200, 720} {
		burnHours := windowH / br
		burnPerHour := br * (1 - slo) * 3600 / budget * 100
		fmt.Printf("| %.1f | %.2f%% | %.0fh | %.2f%% |\n", br, br*(1-slo)*100, burnHours, burnPerHour)
	}

	// 多窗口系数：在 window 内允许烧掉 budgetFrac 的预算，燃烧率该是多少？
	// BR = 消耗比例 × (总窗口 / 观察窗口)
	fmt.Println("\n| 档位 | 观察窗口 | 允许消耗 | 系数 BR | 对应错误率 |")
	fmt.Println("|---|---|---|---|---|")
	type tier struct {
		name   string
		window time.Duration
		frac   float64
	}
	for _, t := range []tier{
		{"快烧 P1", 1 * time.Hour, 0.02},
		{"慢烧 P2", 6 * time.Hour, 0.05},
		{"趋势 P3", 3 * 24 * time.Hour, 0.10},
	} {
		br := t.frac * windowH / t.window.Hours()
		fmt.Printf("| %s | %s | %.0f%% | %.1f | %.2f%% |\n",
			t.name, t.window, t.frac*100, br, br*(1-slo)*100)
	}

	// 一次具体故障吃掉多少预算：30 秒全挂 vs 5 分钟 20% 错误。
	fmt.Println()
	for _, ev := range []struct {
		name   string
		sec    float64
		errPct float64
	}{
		{"30 秒 100% 不可用", 30, 1.0},
		{"5 分钟 20% 错误", 300, 0.20},
		{"10 分钟 100% 不可用", 600, 1.0},
	} {
		used := ev.sec * ev.errPct
		fmt.Printf("%s → 消耗 %.2f 秒额度，占 30 天预算 %.2f%%\n", ev.name, used, used/budget*100)
	}
}
