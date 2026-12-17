package main

import (
	"fmt"
	"math"
)

type res struct {
	name    string
	testedQ float64 // 单节点压测拐点：这台机器最多能持续承受的 QPS
}

func nodes(demand float64, rs []res, safe float64) (int, string) {
	need, who := 0, ""
	for _, r := range rs {
		if n := int(math.Ceil(demand / (r.testedQ * safe))); n > need {
			need, who = n, r.name // 取最紧的那类资源，不是相加
		}
	}
	return need, who
}

func main() {
	peak, growth, safe, azs, redundancy := 3000.0, 0.2, 0.7, 3, 1
	rs := []res{{"CPU", 1000}, {"内存", 900}, {"连接数", 800}, {"带宽/IOPS", 1100}}
	demand := peak * (1 + growth) // 峰值 3000 × 增长余量 1.2 = 3600 QPS
	for _, r := range rs {
		n, _ := nodes(demand, []res{r}, safe)
		fmt.Printf("%s：压测 %.0f × 70%% = %.0f QPS → 需 %d 台\n", r.name, r.testedQ, r.testedQ*safe, n)
	}
	base, who := nodes(demand, rs, safe)
	azFactor := 1.0
	if azs > 1 {
		azFactor = 1 / (1 - 1/float64(azs)) // 3AZ：任一个 AZ 挂了，剩下 2/3 要扛全部流量
	}
	azBase, _ := nodes(demand*azFactor, rs, safe)
	total := azBase + redundancy
	if total < azs {
		total = azs
	}
	fmt.Printf("需求 %.0f QPS，瓶颈 %s：单机房 %d + N+1 = %d 台\n", demand, who, base, base+redundancy)
	fmt.Printf("跨 %dAZ 系数 %.2f：需求 %.0f QPS，基础 %d + N+1 = %d 台\n", azs, azFactor, demand*azFactor, azBase, total)
	fmt.Println("--- 安全水位 70% 的来历：M/M/1 平均停留时间倍数 = 1/(1-ρ) ---")
	for _, rho := range []float64{0.5, 0.7, 0.8, 0.9, 0.95} {
		fmt.Printf("利用率 %2.0f%% → %.1f 倍\n", rho*100, 1/(1-rho))
	}
}