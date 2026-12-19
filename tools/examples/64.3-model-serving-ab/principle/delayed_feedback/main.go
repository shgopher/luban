// 64.3 原理版：延迟转化如何让第 1 天的 A/B 结论反过来。
// 为了让手算和程序输出完全一致，这里不掷骰子，而是把每个用户的转化和延迟按固定规则摆好。
package main

import (
	"fmt"
	"math"
)

// pvalue 用两比例 z 检验算 B 相对 A 的 lift 和双侧 p 值。
// lift = (B 的转化率 - A 的转化率) / A 的转化率。
func pvalue(xA, nA, xB, nB int) (lift, p float64) {
	pA := float64(xA) / float64(nA)
	pB := float64(xB) / float64(nB)
	if pA == 0 {
		return 0, 1
	}
	se := math.Sqrt(pA*(1-pA)/float64(nA) + pB*(1-pB)/float64(nB))
	if se == 0 {
		return (pB - pA) / pA, 1
	}
	z := (pB - pA) / se
	p = math.Erfc(math.Abs(z) / math.Sqrt2) // 双侧 p 值
	return (pB - pA) / pA, p
}

// observed 返回第 day 天结束时已经看到的转化数。
func observed(arm, day int) int {
	conv := 500 // A 组：10% 转化
	if arm == 1 {
		conv = 600 // B 组：12% 转化
	}
	cnt := 0
	for i := 0; i < conv; i++ {
		delay := i % 7 // A 组延迟 0..6 天均匀分布
		if arm == 1 && i < 360 {
			delay = 6 // B 组 60% 的转化（360 人）拖到第 6 天
		} else if arm == 1 {
			delay = (i - 360) % 7 // 剩下 240 人延迟 0..6 天均匀分布
		}
		if delay < day {
			cnt++
		}
	}
	return cnt
}

func main() {
	const n = 5000
	fmt.Println("=== 同一批实验，不同观察窗口（真实 CVR：A=10%，B=12%）===")
	fmt.Printf("%-4s %-9s %-9s %-7s %-9s %s\n", "day", "A CVR", "B CVR", "lift", "p", "结论")
	for _, day := range []int{1, 3, 7} {
		xA, xB := observed(0, day), observed(1, day)
		lift, p := pvalue(xA, n, xB, n)
		verdict := "不显著/不可下结论"
		if p < 0.05 {
			if lift > 0 {
				verdict = "显著正向"
			} else {
				verdict = "显著负向（延迟偏差）"
			}
		}
		fmt.Printf("%-4d %-9.4f %-9.4f %-7.2f %-9.4f %s\n",
			day, float64(xA)/n, float64(xB)/n, lift, p, verdict)
	}
	// 护栏指标：A 组 5 个错误（0.10%），B 组 25 个错误（0.50%）。
	fmt.Printf("\n护栏：错误率 A=%.2f%% B=%.2f%%（阈值 0.30%%，B 越界，应停止/回滚）\n",
		float64(5)/n*100, float64(25)/n*100)
	fmt.Println("\n结论：延迟转化让 B 在第 1/3 天被低估；业务指标第 7 天变好，但错误率护栏早已否决。")
}