package main

import (
	"fmt"
	"math/rand"
	"sort"
)

// 模型假设（改这几个数就能复算）：
//   200 PR/天、8 小时；lint 失败 15%、测试失败 10%、e2e 失败 3%
//   阶段耗时：lint 1.5、build 4、unit 6、e2e 10 分钟
//   “失败”只影响是否继续，不影响已消耗的时间。
func pipelineMinutes(r *rand.Rand, lintFirst bool) float64 {
	const lint, build, unit, e2e = 1.5, 4.0, 6.0, 10.0
	if lintFirst {
		if r.Float64() < 0.15 {
			return lint
		}
		if r.Float64() < 0.10 {
			return lint + build
		}
		if r.Float64() < 0.03 {
			return lint + build + unit
		}
		return lint + build + unit + e2e
	}
	// build 先跑：lint 失败时，4 分钟构建已经白做
	if r.Float64() < 0.15 {
		return build + lint
	}
	if r.Float64() < 0.10 {
		return build + lint + unit
	}
	if r.Float64() < 0.03 {
		return build + lint + unit + e2e
	}
	return build + lint + unit + e2e
}

type stats struct {
	rho, meanWait, p95Lead, meanLead float64
}

// simulate 用 FIFO + 固定 runner 池模拟一天：λ 个/小时，hours 小时。
func simulate(runners int, lambda, hours float64, lintFirst bool, seed int64) stats {
	r := rand.New(rand.NewSource(seed))
	n := int(lambda * hours)
	arrivals := make([]float64, n)
	t := 0.0
	for i := range arrivals {
		t += r.ExpFloat64() / lambda * 60 // 指数到达间隔，单位分钟
		arrivals[i] = t
	}
	free := make([]float64, runners) // 每个 runner 的下一个空闲时刻
	leads := make([]float64, n)
	var waits, busy float64
	for i, a := range arrivals {
		best := 0
		for j := 1; j < runners; j++ {
			if free[j] < free[best] {
				best = j
			}
		}
		start := a
		if free[best] > start {
			start = free[best]
		}
		svc := pipelineMinutes(r, lintFirst)
		free[best] = start + svc
		waits += start - a
		leads[i] = free[best] - a
		busy += svc
	}
	sort.Float64s(leads)
	p95 := leads[int(0.95*float64(n))]
	return stats{
		rho:      busy / (float64(runners) * hours * 60),
		meanWait: waits / float64(n),
		meanLead: sum(leads) / float64(n),
		p95Lead:  p95,
	}
}

func sum(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s
}

func expectedMinutes(lintFirst bool) float64 {
	const lint, build, unit, e2e = 1.5, 4.0, 6.0, 10.0
	const pLint, pTest = 0.15, 0.10
	pass := 1 - pLint
	if lintFirst {
		return lint + pass*build + pass*(1-pTest)*(unit+e2e)
	}
	return build + lint + pass*unit + pass*(1-pTest)*e2e
}

func main() {
	const lambda, hours = 25.0, 8.0 // 200 PR / 8 小时

	fmt.Println("== 门禁顺序：解析值（200 PR/天）==")
	for _, lintFirst := range []bool{true, false} {
		name := "build 先跑"
		if lintFirst {
			name = "lint 先跑"
		}
		m := expectedMinutes(lintFirst)
		fmt.Printf("%-10s 平均 %.2f 分钟/PR  runner 机时 %4.0f 分钟/天\n", name, m, m*200)
	}

	fmt.Println("\n== 队列：不同 runner 数（lint 先跑，单日 200 PR 样本）==")
	fmt.Printf("%-6s %5s %8s %10s %12s\n", "runner", "ρ", "平均等待", "平均端到端", "P95 端到端")
	for _, runners := range []int{8, 10, 12, 14, 16, 20} {
		st := simulate(runners, lambda, hours, true, 42)
		fmt.Printf("%-6d %5.2f %6.1f 分 %8.1f 分 %10.1f 分\n",
			runners, st.rho, st.meanWait, st.meanLead, st.p95Lead)
	}
}
