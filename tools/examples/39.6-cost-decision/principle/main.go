package main

import "fmt"

// 原理版：一次架构改动值不值得做，先扣掉「持续利息」，再看一次性投入多久回本。
// 单价全是演示口径，不是任何厂商报价；真实决策把参数换成自己的账。
type plan struct {
	name            string
	monthlySave     float64 // 每月省下的资源费
	monthlyInterest float64 // 每月新增的人力 + 工具 + 风险期望
	oneTime         float64 // 一次性投入
}

func main() {
	const fte = 35000.0 // 一名全职工程师的月成本（示例）
	plans := []plan{
		{"关掉闲置环境", 4000, 0, 0},
		{"加一层缓存", 3000, 0.1*fte + 800, 30000},
		{"迁到托管服务", 27000 + 4167 - (19160 + 800), 0, 9500},
	}

	fmt.Println("方案              月省    月利息   一次性   回本月   结论")
	for _, p := range plans {
		net := p.monthlySave - p.monthlyInterest // 净收益：每月真正留下的钱
		payback, decision := "∞", "不做"
		if net > 0 {
			payback = "0"
			if p.oneTime > 0 {
				payback = fmt.Sprintf("%.1f", p.oneTime/net)
			}
			if p.oneTime/net < 12 {
				decision = "做"
			}
		}
		fmt.Printf("%-16s %8.0f %8.0f %8.0f %8s   %s\n", p.name, p.monthlySave, p.monthlyInterest, p.oneTime, payback, decision)
	}
}
