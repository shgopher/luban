// 52.4 原理版：门禁顺序、排队、抖动三个数字的可复算模型。
// 固定 seed=42，纯标准库：go run main.go
package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

const (
	lintMin, buildMin, unitMin = 1.5, 4.0, 6.0
	pLint, pTest, pE2E         = 0.15, 0.10, 0.03
	arrivals, hours, seed      = 200.0, 8.0, int64(42)
	pricePerMin                = 0.008 // 美元 / runner 分钟（示例价）
)

// 解析期望：每一步只在前一步通过后才跑到，失败率是条件概率。
func expectedMinutes(lintFirst bool, e2e float64) float64 {
	pass := 1 - pLint
	if lintFirst {
		return lintMin + pass*buildMin + pass*(1-pTest)*(unitMin+e2e)
	}
	return buildMin + lintMin + pass*unitMin + pass*(1-pTest)*e2e
}

// 单条流水线的耗时：逐步抽样，命中失败即停。
func pipelineMinutes(r *rand.Rand, lintFirst bool, e2e float64) float64 {
	if r.Float64() < pLint { // lint 失败
		if lintFirst {
			return lintMin
		}
		return buildMin + lintMin
	}
	if r.Float64() < pTest { // 第二道门禁失败
		if lintFirst {
			return lintMin + buildMin // unit 还没开始
		}
		return buildMin + lintMin + unitMin // unit 已经跑完
	}
	if r.Float64() < pE2E { // 第三道门禁失败：e2e 还没开始
		if lintFirst {
			return lintMin + buildMin + unitMin
		}
		// build 先跑时第三道门禁挂在 e2e 之后，e2e 时间已经花掉
		return buildMin + lintMin + unitMin + e2e
	}
	return lintMin + buildMin + unitMin + e2e
}

type stats struct {
	rho, svc, wait, lead, p95 float64
}

// simulate：FIFO + 固定 runner 池，单日 arrivals 个 PR；ρ 用样本忙时/可用机时算。
func simulate(runners int, e2e float64, lintFirst bool) stats {
	r := rand.New(rand.NewSource(seed))
	lambda := arrivals / hours
	ins := make([]float64, int(arrivals))
	t := 0.0
	for i := range ins {
		t += r.ExpFloat64() / lambda * 60 // 指数到达间隔，分钟
		ins[i] = t
	}
	free := make([]float64, runners)
	leads := make([]float64, len(ins))
	var waits, busy float64
	for i, a := range ins {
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
		svc := pipelineMinutes(r, lintFirst, e2e)
		free[best] = start + svc
		waits += start - a
		leads[i] = free[best] - a
		busy += svc
	}
	sort.Float64s(leads)
	n := float64(len(ins))
	return stats{
		rho:  busy / (float64(runners) * hours * 60),
		svc:  busy / n,
		wait: waits / n,
		lead: sum(leads) / n,
		p95:  leads[int(0.95*float64(len(leads)))],
	}
}

func sum(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s
}

func flakeProb(n int, p float64) float64 { return 1 - math.Pow(1-p, float64(n)) }

func main() {
	lint := expectedMinutes(true, 10)
	build := expectedMinutes(false, 10)
	fmt.Println("== 门禁顺序：解析值（200 PR/天）==")
	fmt.Printf("lint 先跑    平均 %.2f 分钟/PR  runner 机时 %4.0f 分钟/天\n", lint, lint*arrivals)
	fmt.Printf("build 先跑   平均 %.2f 分钟/PR  runner 机时 %4.0f 分钟/天\n", build, build*arrivals)
	fmt.Printf("理论负载 λ×E[S]/8 = %.2f\n", arrivals/hours*lint/60/8)

	fmt.Println("\n== 队列：seed 42 单日 200 PR 样本 ==")
	fmt.Printf("%-7s %8s %6s %6s %10s %10s %10s\n", "runner", "样本ρ", "样本均值", "平均等待", "平均端到端", "P95端到端", "e2e分钟")
	for _, runners := range []int{8, 10, 12, 14, 16, 20} {
		st := simulate(runners, 10, true)
		fmt.Printf("%-7d %8.2f %6.2f 分 %6.1f 分 %8.1f 分 %8.1f 分 %10d\n",
			runners, st.rho, st.svc, st.wait, st.lead, st.p95, 10)
	}
	st8 := simulate(8, 10, true)
	st8short := simulate(8, 5, true)
	fmt.Printf("%-7d %8.2f %6.2f 分 %6.1f 分 %8.1f 分 %8.1f 分 %10d\n",
		8, st8short.rho, st8short.svc, st8short.wait, st8short.lead, st8short.p95, 5)
	fmt.Printf("e2e 10→5：平均端到端 -%.1f 分，P95 -%.1f 分（同 8 runner）\n",
		st8.lead-st8short.lead, st8.p95-st8short.p95)

	fmt.Println("\n== 门禁顺序敏感度：lint 失败率变化（Δ = 先 build 的均值 − 先 lint 的均值）==")
	for _, p := range []float64{0.01, 0.05, 0.15, 0.40} {
		// Δ = p×build + (1−p)×pTest×unit；只有 p 变，pTest 固定 0.10。
		delta := p*buildMin + (1-p)*pTest*unitMin
		fmt.Printf("lint 失败率 %4.0f%%：先跑 lint 省 %.2f 分钟/PR\n", p*100, delta)
	}

	fmt.Println("\n== 抖动与取消（解析值）==")
	fmt.Printf("flake 0.1%%×500: %.1f%%  0.01%%×500: %.1f%%\n",
		flakeProb(500, 0.001)*100, flakeProb(500, 0.0001)*100)
	fmt.Printf("随机红成本 %.0f 分钟/天，$%.0f/月\n",
		flakeProb(500, 0.001)*lint*arrivals, flakeProb(500, 0.001)*lint*arrivals*pricePerMin*30)
	fmt.Printf("取消 25%% 过期构建省 %.0f 分钟/天，$%.0f/月\n",
		lint*arrivals*0.25, lint*arrivals*0.25*pricePerMin*30)
	reach := arrivals * (1 - pLint) * (1 - pTest)
	fmt.Printf("能到 e2e 的 PR %.0f 个/天；每 PR 全量 %.0f 分钟，冒烟+定时全量 %.0f 分钟，夜间 2 次 %.0f 分钟\n",
		reach, reach*10, reach*2+hours*60/30*10, 2*10.0)
}
