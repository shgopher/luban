package main

import (
	"fmt"
	"math"
)

// closedLoopQPS：闭环吞吐 = 并发用户数 ÷ 单请求延迟（秒）。
func closedLoopQPS(users int, latencyMs float64) float64 {
	return float64(users) / (latencyMs / 1000)
}

// littleConcurrency：维持目标 QPS 所需的并发数 = QPS × 延迟（秒）。
func littleConcurrency(qps, latencyMs float64) int {
	return int(math.Ceil(qps * latencyMs / 1000))
}

type resource struct {
	name      string
	testedQPS float64 // 单节点压测拐点，不是理论算力
}

// capacityNodes：四类资源分别算节点数，取最紧的那个，不能相加。
func capacityNodes(demand float64, rs []resource, safe float64) (int, string, []int) {
	need := make([]int, len(rs))
	worst, who := 0, ""
	for i, r := range rs {
		need[i] = int(math.Ceil(demand / (r.testedQPS * safe)))
		if need[i] > worst {
			worst, who = need[i], r.name
		}
	}
	return worst, who, need
}

// azPlan：先按 AZ 系数放大需求并取整，再加 N+1；不能拿取整后的基础数直接乘系数。
func azPlan(demand, nodeCap float64, azs int) (base, total int, factor float64) {
	factor = 1 / (1 - 1/float64(azs))
	base = int(math.Ceil(demand * factor / nodeCap))
	if base < azs {
		base = azs
	}
	return base, base + 1, factor
}

// finopsSummary：三把刀按顺序作用，每一步只拿上一步剩下的基数算。
func finopsSummary(total, compute, storage, obs, orders float64, ratios []float64) (before, after, saving float64) {
	remaining := compute
	for _, r := range ratios {
		s := remaining * r
		remaining -= s
		saving += s
	}
	saving += storage*0.50 + obs*0.40
	return total / orders, (total - saving) / orders, saving
}

func main() {
	// [1] 压测方法论：闭环会跟着延迟自我限速；开环按固定速率发，并发由 QPS × 延迟反推。
	fmt.Printf("[1] 压测方法论：闭环 200 用户 @40ms = %.0f QPS；服务慢到 100ms 只剩 %.0f QPS；开环 5000 QPS @100ms 需要 %d 并发\n",
		closedLoopQPS(200, 40), closedLoopQPS(200, 100), littleConcurrency(5000, 100))

	// [2] 容量模型：峰值 3000 × 增长 1.2 = 3600 QPS；四类资源各算节点数，取最紧的。
	peak, growth, safe := 3000.0, 0.2, 0.7
	demand := peak * (1 + growth)
	rs := []resource{{"CPU", 1000}, {"内存", 900}, {"连接数", 800}, {"带宽", 1100}}
	base, who, need := capacityNodes(demand, rs, safe)
	azBase, azTotal, _ := azPlan(demand, rs[2].testedQPS*safe, 3)
	fmt.Printf("[2] 容量模型：需求 %.0f QPS → CPU %d / 内存 %d / 连接数 %d / 带宽 %d，瓶颈%s；单机房 %d + N+1 = %d 台；跨 3AZ %d + N+1 = %d 台\n",
		demand, need[0], need[1], need[2], need[3], who, base, base+1, azBase, azTotal)

	// [3] 冗余系数：N+1 与跨 AZ 是两种故障域，叠加时先放大需求再取整、再加 1 台。
	azFactor := 1 / (1 - 1/float64(3))
	spreadLeft := 5 // 8 台按 3/3/2 打散，坏掉 3 台的那个 AZ 后剩 5 台
	fmt.Printf("[3] 冗余系数：基础 %d 台；N+1 = %d 台（%d/%d≈%.2f）；跨 3AZ %.1f 倍需求 → %d + N+1 = %d 台（%d/%d≈%.2f）；只在 8 台里打散时掉 3 台剩 %d×%.0f=%.0f QPS\n",
		base, base+1, base+1, base, float64(base+1)/float64(base), azFactor, azBase, azTotal, azTotal, base, float64(azTotal)/float64(base), spreadLeft, rs[2].testedQPS*safe, float64(spreadLeft)*rs[2].testedQPS*safe)

	// [4] FinOps 实践：先看单位成本，再让三把刀按剩余基数依次作用。
	total, compute, storage, obs, orders := 270000.0, 120000.0, 60000.0, 20000.0, 500000.0
	ratios := []float64{0.30, 0.40, 0.05}
	before, after, saving := finopsSummary(total, compute, storage, obs, orders, ratios)
	naive := compute*(ratios[0]+ratios[1]+ratios[2]) + storage*0.50 + obs*0.40
	fmt.Printf("[4] FinOps 实践：%.0f 元 ÷ %.0f 单 = %.3f 元/单；三把刀顺序作用省 %.0f 元（%.1f%%）→ %.0f 元 → %.3f 元/单；比例直接相加高估 %.0f 元\n",
		total, orders, before, saving, saving/total*100, total-saving, after, naive-saving)
}
