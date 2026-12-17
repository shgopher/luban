// 第 L3 篇总纲的教学模型：把「质量属性要落到数字」和「目标互相冲突」跑成一张账。
// 三档方案、权重和分项数字都是示例参数，不是任何线上系统的实测；真实组件与失败路径在各章生产版。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import "fmt"

type arch struct {
	name      string
	latencyMS float64 // 下单接口 P99，越小越好
	availPct  float64 // 可用性，越大越好
	costMul   float64 // 相对单体的资源成本倍数，越小越好
	maint     float64 // 可维护性打分 1–5，越大越好
}

// downtimeMinutes 把「几个 9」换算成一年停机分钟数。一年按 365 天算。
func downtimeMinutes(availPct float64) float64 {
	return (1 - availPct/100) * 365 * 24 * 60
}

// latencyBudget 把端到端目标拆给各段，返回剩余预算；负数表示超支。
func latencyBudget(target int, parts ...int) int {
	sum := 0
	for _, p := range parts {
		sum += p
	}
	return target - sum
}

// score 把四个分项归一到 0–100 后按权重相加。归一化只用这三档方案里的最小/最大值，
// 换一组候选方案，分数会变——所以它只用来演示「权重变了，选择会变」，不是通用评分器。
func score(a arch, wLat, wAvail, wCost, wMaint float64) float64 {
	lat := (300 - a.latencyMS) / (300 - 120) * 100
	av := (a.availPct - 99.9) / (99.999 - 99.9) * 100
	cost := (6.0 - a.costMul) / (6.0 - 1.0) * 100
	mt := (a.maint - 1) / (5 - 1) * 100
	return wLat*lat + wAvail*av + wCost*cost + wMaint*mt
}

func pick(archs []arch, name string, wLat, wAvail, wCost, wMaint float64) {
	best := 0
	bestScore := -1.0
	fmt.Printf("%s（权重 延迟%.0f%%/可用性%.0f%%/成本%.0f%%/可维护%.0f%%）：\n",
		name, wLat*100, wAvail*100, wCost*100, wMaint*100)
	for i, a := range archs {
		s := score(a, wLat, wAvail, wCost, wMaint)
		fmt.Printf("  %-10s 延迟%3.0fms 可用性%.3f%%(年停%7.1f分) 成本%.1fx 维护%d → %.1f分\n",
			a.name, a.latencyMS, a.availPct, downtimeMinutes(a.availPct), a.costMul, int(a.maint), s)
		if s > bestScore {
			bestScore, best = s, i
		}
	}
	fmt.Printf("  → 选 %s\n", archs[best].name)
}

func main() {
	fmt.Println("① 几个 9 换算成停机时间（一年 365 天）")
	for _, p := range []float64{99.9, 99.95, 99.99, 99.999} {
		fmt.Printf("  %.3f%% → 年停 %7.1f 分钟 / 月停 %5.1f 分钟\n", p, downtimeMinutes(p), downtimeMinutes(p)/12)
	}

	fmt.Println("② 端到端 300ms 预算拆给各段")
	parts := []int{20, 15, 80, 120, 25}
	fmt.Printf("  网关20+鉴权15+服务80+DB120+网络25 = %dms，剩余 %dms\n", 260, latencyBudget(300, parts...))
	fmt.Printf("  DB 从120涨到180 → 剩余 %dms（超支，必须砍某段或改目标）\n", latencyBudget(300, 20, 15, 80, 180, 25))

	archs := []arch{
		{"单体", 300, 99.9, 1.0, 5},
		{"同城双活", 150, 99.99, 2.5, 3},
		{"单元化多活", 120, 99.999, 6.0, 1},
	}
	fmt.Println("③ 同一组方案，换权重就换赢家（分项数字为示例）")
	pick(archs, "成本优先", 0.05, 0.05, 0.80, 0.10)
	pick(archs, "均衡", 0.25, 0.25, 0.25, 0.25)
	pick(archs, "可用性优先", 0.10, 0.80, 0.05, 0.05)
}
