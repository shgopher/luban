package main

import (
	"fmt"
	"sort"
)

type debt struct {
	name                string
	principal, interest float64 // 本金 / 月利息，单位：人日
	exposure, age       int     // 影响面 1–5 分 / 已拖的月数
}

// score 越大越先还：利息高、影响面大、拖得久，且还起来不贵。
func score(d debt) float64 {
	return d.interest * float64(d.exposure) * (1 + float64(d.age)/24) / d.principal
}

func main() {
	debts := []debt{
		{"支付回调重复扣款", 8, 3, 5, 18},
		{"集成测试 flaky", 5, 2, 4, 12},
		{"配置漂移", 3, 1.5, 3, 6},
		{"鉴权模型双轨", 20, 4, 4, 30},
		{"缺少 runbook", 4, 1, 2, 20},
		{"单体模块边界混乱", 60, 6, 3, 40},
	}
	sort.Slice(debts, func(i, j int) bool { return score(debts[i]) > score(debts[j]) })

	budget, spent, saved := 40.0, 0.0, 0.0
	for _, d := range debts {
		mark := "下季度再做" // 预算装不下，按顺序留到后面
		if spent+d.principal <= budget {
			spent += d.principal
			saved += d.interest * 3 // 还完一条，一个季度省下 3 个月的利息
			mark = "本季度还"
		}
		fmt.Printf("%-18s 本金%3.0f 月息%3.1f 分%6.2f  %s\n", d.name, d.principal, d.interest, score(d), mark)
	}
	fmt.Printf("预算 %.0f 人日，用掉 %.0f 人日；每季度少损失 %.1f 人日，回本约 %.1f 个月\n",
		budget, spent, saved, spent/(saved/3))
}
