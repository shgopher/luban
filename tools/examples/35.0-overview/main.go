// 第 35 章 可用性 · 概论：把「几个 9」换成停机时间，再用 MTBF / MTTR 拆账。
// 所有输入都是示例值，不是任何系统的实测；只用标准库，go run . 可复跑。
package main

import (
	"fmt"
	"math"
)

const yearSec = 365 * 24 * 60 * 60

func hms(sec int64) string {
	return fmt.Sprintf("%dh%dm%ds", sec/3600, sec%3600/60, sec%60)
}

// 年停机秒数：可用率 = 1 - 10^(-nines)，nines 是小数点后连续 9 的个数。
func downtime(nines int) int64 {
	return int64(math.Round(float64(yearSec) * math.Pow(10, -float64(nines))))
}

// 可用率 A = MTBF / (MTBF + MTTR)；输入单位统一为小时。
func availability(mtbf, mttr float64) float64 {
	return mtbf / (mtbf + mttr)
}

func main() {
	fmt.Println("【几个 9 换算成年停机】一年按 365 天，月按 1/12 年")
	for n := 2; n <= 5; n++ {
		down := downtime(n)
		month := int64(math.Round(float64(down) / 12))
		pct := math.Round(100*(1-math.Pow(10, -float64(n)))*1e6) / 1e6 // 去掉浮点尾数
		fmt.Printf("  %d 个 9（%g%%）：年停 %s，月停 %s\n", n, pct, hms(down), hms(month))
	}

	mtbf, mttr := 720.0, 1.0 // 示例：平均 30 天坏一次、每次 1 小时恢复
	a := availability(mtbf, mttr)
	fmt.Println("\n【可用率公式】A = MTBF / (MTBF + MTTR)")
	fmt.Printf("  MTBF=%.0fh，MTTR=%.0fh → A=%.4f%%，年停约 %.2f 小时\n",
		mtbf, mttr, a*100, 8760*(1-a))
	fmt.Printf("  MTBF 翻倍到 %.0fh → A=%.4f%%\n", 2*mtbf, availability(2*mtbf, mttr)*100)
	fmt.Printf("  MTTR 减半到 %.0f 分钟 → A=%.4f%%\n", mttr*30, availability(mtbf, mttr/2)*100)
	fmt.Println("  两条路算出同一个数：数学上等价，代价并不等价（见正文）。")

	single := 0.99
	independent := 1 - math.Pow(1-single, 2) // 假设两副本故障互相独立
	shared := single                         // 假设共享同一故障源，一起挂
	fmt.Printf("\n【两台 99%% 副本并联】独立假设：%.2f%%；共享故障源假设：%.2f%%\n",
		independent*100, shared*100)
	fmt.Println("  后者不是实测，是用来说明「共享等于没备」的假设值。")
}
