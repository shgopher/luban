// 63.1 原理版：一条推荐漏斗的「候选数量 + 延迟账」。
// 只依赖标准库：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"sort"
)

const universe = 10_000_000 // 候选池总量：召回只从里面捞出千级

type channel struct {
	name string
	ids  []int
	ms   float64 // 这一路召回单独的 p99（毫秒）
}

type stage struct {
	name      string
	in, out   int
	perItemMs float64 // 每条候选的计算耗时（毫秒）
	fixedMs   float64 // 召回用并行通道的固定耗时，不走 perItemMs
}

func (s stage) cost() float64 {
	if s.fixedMs > 0 {
		return s.fixedMs
	}
	return float64(s.in) * s.perItemMs
}

func idRange(lo, hi int) []int {
	out := make([]int, 0, hi-lo)
	for i := lo; i < hi; i++ {
		out = append(out, i)
	}
	return out
}

// topK 按 score 从高到低取前 k 个；同分按 id 小的在前，保证每次输出一致。
func topK(ids []int, k int, score func(int) float64) []int {
	cp := append([]int(nil), ids...)
	sort.Slice(cp, func(i, j int) bool {
		si, sj := score(cp[i]), score(cp[j])
		if si != sj {
			return si > sj
		}
		return cp[i] < cp[j]
	})
	if k > len(cp) {
		k = len(cp)
	}
	return cp[:k]
}

func main() {
	// 1) 多路召回：5 路各自覆盖一段候选，id 重叠的部分要去重。
	channels := []channel{
		{"热门", idRange(0, 600), 25},
		{"兴趣", idRange(500, 1200), 20},
		{"标签", idRange(1100, 1600), 15},
		{"新内容", idRange(1500, 1900), 10},
		{"运营规则", idRange(1700, 2000), 8},
	}
	seen := map[int]bool{}
	sumIDs, serial, parallel := 0, 0.0, 0.0
	for _, c := range channels {
		sumIDs += len(c.ids)
		serial += c.ms
		if c.ms > parallel {
			parallel = c.ms
		}
		for _, id := range c.ids {
			seen[id] = true
		}
	}
	recalled := make([]int, 0, len(seen))
	for id := range seen {
		recalled = append(recalled, id)
	}
	sort.Ints(recalled)

	// 2) 粗排：轻量打分，从召回结果里取前 200。
	coarse := topK(recalled, 200, func(id int) float64 {
		return float64((id*37+11)%1000) / 1000
	})
	// 3) 精排：重模型打分，从粗排结果里取前 20。
	fine := topK(coarse, 20, func(id int) float64 {
		return float64((id*91+7)%1000) / 1000
	})
	// 4) 重排：每类（这里用 id%5 代表 5 个类目）最多 2 条，从 20 条里凑 10 条。
	reranked := make([]int, 0, 10)
	perCat := map[int]int{}
	for _, id := range fine {
		if perCat[id%5] < 2 {
			perCat[id%5]++
			reranked = append(reranked, id)
		}
	}

	stages := []stage{
		{"召回（5路并行）", universe, len(recalled), 0, parallel},
		{"粗排", len(recalled), len(coarse), 0.005, 0},
		{"精排", len(coarse), len(fine), 0.15, 0},
		{"重排", len(fine), len(reranked), 0.25, 0},
	}

	fmt.Println("=== 漏斗：每层缩多少、花多少 ===")
	fmt.Printf("%-18s %-18s %-10s %-22s %8s %8s\n", "阶段", "候选", "缩小", "耗时算式", "耗时ms", "累计ms")
	cum, chain := 0.0, 0.0
	costs := make([]float64, len(stages))
	for i, s := range stages {
		c := s.cost()
		costs[i] = c
		chain += c
		cum += c
		expr := fmt.Sprintf("max(25,20,15,10,8)")
		if s.fixedMs == 0 {
			expr = fmt.Sprintf("%d×%.3g", s.in, s.perItemMs)
		}
		fmt.Printf("%-18s %-18s %-10s %-22s %8.1f %8.1f\n", s.name,
			fmt.Sprintf("%d → %d", s.in, s.out),
			fmt.Sprintf("%dx", s.in/s.out), expr, c, cum)
	}

	// 预算从用户侧倒推：用户能忍 200ms，扣掉网关、特征、网络和兜底预留，才是模型链路的钱。
	const (
		userWaitMs = 200.0
		gatewayMs  = 10.0
		featureMs  = 20.0
		networkMs  = 30.0
		reserveMs  = 20.0 // 兜底预留：超时后还能读一次缓存热门榜
	)
	modelBudget := userWaitMs - gatewayMs - featureMs - networkMs - reserveMs
	fmt.Printf("\n端到端 %.0fms = 网关 %.0f + 特征 %.0f + 网络 %.0f + 兜底预留 %.0f + 模型预算 %.0f\n",
		userWaitMs, gatewayMs, featureMs, networkMs, reserveMs, modelBudget)
	fmt.Printf("模型链路 %.0fms / 模型预算 %.0fms → 余量 %.0fms\n", chain, modelBudget, modelBudget-chain)

	// 场景：产品要求把精排单条耗时从 0.15ms 提到 0.4ms（200 条 → 80ms）。
	fineHeavy := stage{"精排(0.4ms/条)", len(coarse), len(fine), 0.4, 0}
	heavyChain := chain - costs[2] + fineHeavy.cost()
	heavyLeft := modelBudget - heavyChain
	fmt.Printf("\n精排单条 0.15 → 0.40ms：精排 %.0fms，链路 %.0fms，余量 %.0fms（< 兜底预留 %.0fms）→ 超支\n",
		fineHeavy.cost(), heavyChain, heavyLeft, reserveMs)

	// 降级闭合：把精排候选砍半 200 → 100，再算一遍。
	half := len(coarse) / 2
	halfCost := float64(half) * 0.4
	halfChain := chain - costs[2] + halfCost
	halfLeft := modelBudget - halfChain
	fmt.Printf("降级：精排候选 %d → %d，精排 %.0fms，链路 %.0fms，余量 %.0fms（≥ %.0fms）→ 预算闭合\n",
		len(coarse), half, halfCost, halfChain, halfLeft, reserveMs)

	fmt.Printf("\n多路召回：串行 %.0fms（25+20+15+10+8） / 并行 %.0fms（取最慢一路）→ 省 %.0fms\n",
		serial, parallel, serial-parallel)
	fmt.Printf("去重：5 路共 %d 条 → 去重后 %d 条（重复 %d 条）\n", sumIDs, len(recalled), sumIDs-len(recalled))
}
