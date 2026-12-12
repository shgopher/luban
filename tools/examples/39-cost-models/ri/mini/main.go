package main

import "fmt"

// 示例单价，不是任何厂商的报价；完整版见 ../main.go。
const (
	onDemand = 1.20 // 按需：元 / 实例·小时
	ri1y     = 0.78 // 1 年承诺：无预付示例价
	spot     = 0.36 // Spot：可中断容量
	hours    = 730.0
)

func main() {
	// 一台按需实例跑满一个月，以及承诺价的用量下限。
	fmt.Printf("按需 1 台·月：%.0f 元\n", onDemand*hours)
	be := ri1y / onDemand
	fmt.Printf("1 年承诺盈亏平衡：%.0f%%（每月 %.1f 小时）\n", be*100, hours*be)

	// 三层负载：基线 100 台全月，波动 20 台占 30%，突发 15 台占 5%。
	waveH, burstH := 0.30*hours, 0.05*hours
	allDemand := 100*hours*onDemand + 20*waveH*onDemand + 15*burstH*onDemand
	peakRI := (100 + 20 + 15) * hours * ri1y
	layered := 100*hours*ri1y + 20*waveH*onDemand + 15*burstH*spot
	fmt.Printf("全部按需：%.0f 元/月\n", allDemand)
	fmt.Printf("峰值全买承诺：%.0f 元/月（省 %.0f%%）\n", peakRI, (1-peakRI/allDemand)*100)
	fmt.Printf("三层买法：%.0f 元/月（省 %.0f%%）\n", layered, (1-layered/allDemand)*100)

	// 承诺买到基线的 120%，多出的 20 台全月空转。
	waste := 20 * hours * ri1y
	fmt.Printf("多承诺 20 台：空转 %.0f 元/月\n", waste)
}
