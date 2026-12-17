package main

import (
	"fmt"
	"math"
)

func main() {
	// 尺子一 · 等待账：Little's law（在制品 ÷ 吞吐）+ 流水线关键路径
	wip, throughput := 60.0, 20.0
	fmt.Printf("尺子一 等待账：WIP %.0f ÷ 吞吐 %.0f/周 = 交付周期 %.1f 周（%.0f 天）\n",
		wip, throughput, wip/throughput, wip/throughput*7)
	checkout, deps, compile, integration, pack := 0.5, 3.0, 4.0, 5.0, 1.0
	unitShard := 6.0/4 + 0.3
	cold := checkout + deps + compile + 6.0 + integration + pack
	cached := checkout + math.Max(unitShard, integration) + pack // 缓存命中：依赖与编译归零
	fmt.Printf("尺子一 关键路径：冷构建 %.1f 分钟 → 缓存+并行 %.1f 分钟（不可缓存的 %.1f 分钟还在）\n",
		cold, cached, checkout+integration+pack)

	// 尺子二 · 爆炸半径账：影响面、染色透传、可退窗口
	qps, grayShare, seconds := 10000.0, 0.05, 60.0
	fmt.Printf("尺子二 爆炸半径：%.0f QPS × %.0f%% × %.0f 秒 = %.0f 个请求\n",
		qps, grayShare*100, seconds, qps*grayShare*seconds)
	for _, hops := range []int{10, 30} {
		fmt.Printf("尺子二 染色透传：每跳 99%%，%d 跳后 %.1f%%（一跳漏传 → 0%%）\n",
			hops, math.Pow(0.99, float64(hops))*100)
	}
	window := math.Min(5, math.Min(30, 30)) // 制品 5 天、配置 30 天、数据 30 天，取最短
	verdict := "GO"
	if window < 30 {
		verdict = "NO-GO"
	}
	fmt.Printf("尺子二 可退窗口：min(制品 5 天, 配置 30 天, 数据 30 天) = %.0f 天；要求 30 天 → %s\n", window, verdict)

	// 尺子三 · 单位成本账：容量连乘 + 单位成本 + 降本顺序
	peak, growth, safe, connBreak := 3000.0, 1.2, 0.70, 800.0
	demand, perNode := peak*growth, connBreak*safe // 连接数拐点 800 × 70% 安全水位 = 560
	base := int(math.Ceil(demand / perNode))
	az := int(math.Ceil(demand*1.5/perNode)) + 1 // 跨 3AZ 先乘 1.5，再加 N+1
	fmt.Printf("尺子三 容量：峰值 %.0f × 增长 %.1f = %.0f QPS，单机连接数限 %.0f QPS → %d 台 + N+1 = %d 台；跨 3AZ = %d 台\n",
		peak, growth, demand, perNode, base, base+1, az)
	cost, orders, lastCost, lastOrders := 270000.0, 500000.0, 200000.0, 300000.0
	unit, lastUnit := cost/orders, lastCost/lastOrders
	fmt.Printf("尺子三 单位成本：¥%.0f ÷ %.0f 单 = ¥%.3f/单；去年 ¥%.3f/单，变化 %.0f%%\n",
		cost, orders, unit, lastUnit, (unit-lastUnit)/lastUnit*100)
	compute := 120000.0
	after := compute * 0.70 * 0.60 * 0.95 // 三刀依次作用在剩余基数上，不能相加
	saved := (compute - after) + 30000 + 8000
	fmt.Printf("尺子三 降本顺序：计算费 ¥%.0f → ¥%.0f（省 %.1f%%），总省 ¥%.0f，总成本 ¥%.0f，¥%.3f/单\n",
		compute, after, (1-after/compute)*100, saved, cost-saved, (cost-saved)/orders)
}