package main

import (
	"fmt"
	"math"
)

type topo struct {
	name     string
	writeRTT float64 // 一次同步写要等的往返时延（ms）
	rpoSec   float64 // 故障时会丢多少秒数据
	rtoHour  float64 // 单次恢复要多少小时
	cost     float64 // 相对成本：单中心 = 1
	after    string  // 单中心/单地域故障后的状态
}

func rpo(sec float64) string {
	if sec >= 3600 {
		return fmt.Sprintf("%.0fh", sec/3600)
	}
	return fmt.Sprintf("%.0fs", sec)
}

func main() {
	const incidents = 4.0       // 假设每年 4 次故障；换数字重跑即可
	const hours = 365 * 24.0    // 一年的小时数

	list := []topo{
		{"单中心 + 异地冷备", 0.5, 24 * 3600, 8.71, 1.00, "整体不可用"},
		{"同城双活 + 异地冷备", 1.5, 30, 0.50, 2.10, "切到同城另一中心"},
		{"两地三中心（异地同步）", 30, 0, 1.0 / 60, 3.10, "切到同城或异地"},
		{"三地五中心", 30, 0, 0.5 / 60, 5.20, "存活地域各担 50%"},
	}

	fmt.Printf("%-24s %7s %6s %7s %7s %9s %5s  %s\n",
		"拓扑", "写延迟", "RPO", "RTO", "年停机", "可用性", "成本", "故障后")
	for _, t := range list {
		down := t.rtoHour * incidents
		avail := 1 - down/hours
		fmt.Printf("%-24s %5.1fms %6s %6.1fmin %6.1fh %8.4f%% %4.1fx  %s\n",
			t.name, t.writeRTT, rpo(t.rpoSec), t.rtoHour*60, down, avail*100, t.cost, t.after)
	}

	fmt.Println("\n每多买一个 9 的边际成本：")
	prevNines, prevCost := 0.0, 0.0
	for i, t := range list {
		avail := 1 - t.rtoHour*incidents/hours
		nines := -math.Log10(1 - avail)
		if i == 0 {
			fmt.Printf("    %-24s %.2f 个 9，成本 %.1fx\n", t.name, nines, t.cost)
			prevNines, prevCost = nines, t.cost
			continue
		}
		dn, dc := nines-prevNines, t.cost-prevCost
		fmt.Printf("    %-24s %.2f 个 9（+%.2f），成本 %.1fx（+%.1fx）→ 每多一个 9 约 %.1fx\n",
			t.name, nines, dn, t.cost, dc, dc/dn)
		prevNines, prevCost = nines, t.cost
	}

	backlogGiB, bwMBs := 4.0, 200.0
	lag := backlogGiB * 1024 / bwMBs
	fmt.Printf("\n跨域异步复制：%.0f GiB 积压、带宽 %.0f MB/s → 滞后 %.0f 秒（这段时间的数据会丢）\n",
		backlogGiB, bwMBs, lag)
	fmt.Printf("失败路径一：带宽降到 50 MB/s → 滞后 %.0f 秒（RPO 随带宽恶化）\n",
		backlogGiB*1024/50)

	fmt.Printf("失败路径二：一次下单 3 次写，异地同步写 30ms/次 → 多花 %.0fms\n", 3*30.0)

	const perSiteCapacity = 60.0 // 双活只按 1.2 倍建：每中心正常只扛 60% 流量
	fmt.Printf("失败路径三：每中心只建 %.0f%% 容量，单边故障后要扛 100%% → 负载 %.0f%%（过载）\n",
		perSiteCapacity, 100.0/perSiteCapacity*100)
}
