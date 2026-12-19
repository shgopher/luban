package main

import "fmt"

// 68.6 原理版：10 个请求（8 好 + 2 坏），按阈值逐档算 FP/FN 与总成本。
// 规则：分数 >= 阈值 判为坏人；误杀单价 20 元，漏杀单价 300 元。

type sample struct {
	score float64
	bad   bool
}

func main() {
	samples := []sample{
		{0.15, false}, {0.25, false}, {0.35, false}, {0.45, false},
		{0.55, false}, {0.65, false}, {0.75, false}, {0.85, false},
		{0.50, true}, {0.80, true},
	}
	const cfp, cfn = 20.0, 300.0
	bestT, bestCost := 0.0, -1.0
	for _, t := range []float64{0.30, 0.50, 0.70, 0.90} {
		fp, fn, passed := 0, 0, 0
		for _, s := range samples {
			flagged := s.score >= t
			if flagged && !s.bad {
				fp++ // 误杀：好人被拦
			}
			if !flagged && s.bad {
				fn++ // 漏杀：坏人被放
			}
			if !flagged {
				passed++
			}
		}
		cost := float64(fp)*cfp + float64(fn)*cfn
		fmt.Printf("阈值=%.2f FP=%d FN=%d 通过率=%.0f%% 成本=%.0f\n",
			t, fp, fn, 100*float64(passed)/float64(len(samples)), cost)
		if bestCost < 0 || cost < bestCost {
			bestT, bestCost = t, cost
		}
	}
	fmt.Printf("最低成本阈值=%.2f 成本=%.0f\n", bestT, bestCost)
}