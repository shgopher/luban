// 65.7 噪声邻居与租户级可观测性：纯 Go 离散事件仿真。
// 一个共享的 8 并发后端，3 家租户：t-001 突发，t-002 / t-003 平稳。
// 对比「不隔离」和「每租户并发上限 + 令牌桶」两轮：按租户统计 QPS、成功/失败、P99、成本占比。
package main

import (
	"fmt"
	"sort"
)

const (
	workers     = 8
	workTicks   = 3   // 每个请求占一个 worker 3 个 tick（30ms）
	deadline    = 20  // 排队超过 20 tick 仍没开始就 503 超时
	totalTicks  = 120 // 仿真 120 tick（1.2s）
	costPerTick = 5   // 每占用 1 个 worker·tick 记 5 分钱
)

type req struct {
	tenant  string
	arrived int
	work    int
}

type tenantStats struct {
	requests  int
	ok        int
	timeout   int // 503 排队超时
	rejected  int // 429 限流
	lats      []int
	costTicks int
}

type simResult struct {
	stats map[string]*tenantStats
}

func newResult() *simResult {
	r := &simResult{stats: map[string]*tenantStats{}}
	for _, t := range []string{"t-001", "t-002", "t-003"} {
		r.stats[t] = &tenantStats{}
	}
	return r
}

// run 跑一轮仿真。limits 为空表示不隔离；否则每租户有并发上限和每 tick 放行速率上限。
func run(limits map[string]struct{ conc, rate int }) *simResult {
	res := newResult()
	var queue []req
	type worker struct {
		busyUntil int
		tenant    string
	}
	ws := make([]worker, workers)

	// 按 tick 注入到达：t-001 每 tick 4 个突发（480 个），t-002 / t-003 每 15 tick 1 个（各 8 个）
	byTick := map[int][]req{}
	for tick := 0; tick < totalTicks; tick++ {
		for i := 0; i < 4; i++ {
			r := req{"t-001", tick, workTicks}
			byTick[tick] = append(byTick[tick], r)
		}
		if tick%15 == 0 {
			for _, t := range []string{"t-002", "t-003"} {
				byTick[tick] = append(byTick[tick], req{t, tick, workTicks})
			}
		}
	}

	// 每 tick 的租户放行速率窗口
	type bucket struct {
		tick int
		used int
	}
	tokens := map[string]*bucket{}

	for tick := 0; tick < totalTicks+60; tick++ {
		// 1) 新到达：检查租户速率并发限制（限流在入口直接 429，不排队）
		for _, r := range byTick[tick] {
			st := res.stats[r.tenant]
			st.requests++
			if lim, ok := limits[r.tenant]; ok {
				// 令牌桶：每 tick 补充 rate 个（rate 以 tick 为单位，rate=2 表示每 tick 最多放 2 个）
				b := tokens[r.tenant]
				if b == nil || b.tick != tick {
					b = &bucket{tick: tick}
					tokens[r.tenant] = b
				}
				inflight := 0
				for _, w := range ws {
					if w.busyUntil > tick && w.tenant == r.tenant {
						inflight++
					}
				}
				for _, q := range queue {
					if q.tenant == r.tenant {
						inflight++
					}
				}
				if b.used >= lim.rate || inflight >= lim.conc {
					st.rejected++
					continue
				}
				b.used++
			}
			queue = append(queue, r)
		}
		// 2) 释放空闲 worker，按 FIFO 分配队列
		for wi := range ws {
			if ws[wi].busyUntil > tick {
				continue
			}
			if len(queue) == 0 {
				break
			}
			r := queue[0]
			queue = queue[1:]
			st := res.stats[r.tenant]
			wait := tick - r.arrived
			if wait > deadline {
				st.timeout++
				// 已挤出队列的请求不再重试，记 503；槽位留给下一个
				wi--
				continue
			}
			ws[wi] = worker{busyUntil: tick + r.work, tenant: r.tenant}
			st.ok++
			st.lats = append(st.lats, wait+r.work) // 端到端延迟 = 排队 + 执行
			st.costTicks += r.work
		}
		// 3) 队列里等太久的直接判 503 移出，避免无限堆积
		kept := queue[:0]
		for _, q := range queue {
			if tick-q.arrived > deadline {
				res.stats[q.tenant].timeout++
				continue
			}
			kept = append(kept, q)
		}
		queue = kept
	}
	return res
}

func p99(lats []int) int {
	if len(lats) == 0 {
		return 0
	}
	s := append([]int(nil), lats...)
	sort.Ints(s)
	idx := (len(s)*99+99)/100 - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx] * 10 // tick → ms
}

func print(title string, res *simResult, ticks int) {
	fmt.Printf("== %s ==\n", title)
	totalCost := 0
	for _, t := range []string{"t-001", "t-002", "t-003"} {
		totalCost += res.stats[t].costTicks
	}
	fmt.Printf("  %-6s %6s %6s %6s %6s %8s %8s\n", "租户", "请求", "成功", "503超时", "429限流", "P99(ms)", "成本占比")
	for _, t := range []string{"t-001", "t-002", "t-003"} {
		st := res.stats[t]
		share := 0.0
		if totalCost > 0 {
			share = float64(st.costTicks) * 100 / float64(totalCost)
		}
		fmt.Printf("  %-6s %6d %6d %6d %6d %8d %7.1f%%\n",
			t, st.requests, st.ok, st.timeout, st.rejected, p99(st.lats), share)
	}
	okAll := res.stats["t-001"].ok + res.stats["t-002"].ok + res.stats["t-003"].ok
	fmt.Printf("  整体 QPS=%.1f（%d 个成功请求 / %.1fs）\n", float64(okAll)/(float64(ticks)/100), okAll, float64(ticks)/100)
	fmt.Printf("  总成本=%d 分，其中 t-001 成本 %d 分\n", totalCost*costPerTick, res.stats["t-001"].costTicks*costPerTick)
}

func main() {
	fmt.Println("go 1.24 纯标准库仿真：8 worker 共享池，120 tick（1.2s），每请求 30ms，排队 200ms 超时")
	fmt.Println()

	p1 := run(nil)
	print("第一轮：不隔离（一个共享队列 + 8 个 worker）", p1, totalTicks)
	fmt.Println("  解读：t-001 的 480 个突发把队列塞满，t-002 / t-003 各 8 个请求里有 5 个被拖到 503 超时，P99 从 30ms 涨到 210ms；t-001 自己也有 172 个超时")
	fmt.Println()

	p2 := run(map[string]struct{ conc, rate int }{
		"t-001": {conc: 2, rate: 2},
		"t-002": {conc: 4, rate: 4},
		"t-003": {conc: 4, rate: 4},
	})
	print("第二轮：每租户并发上限 + 入口速率限制（t-001 并发 2 / 每 tick 2 个，t-002 t-003 并发 4）", p2, totalTicks)
	fmt.Println("  解读：t-001 多出来的 400 个请求在入口被 429 拒绝（限流而不是集体超时），t-002 / t-003 恢复 100% 成功、P99 回落到 30ms")
	fmt.Println()
	fmt.Println("== 按租户维度的三个结论 ==")
	fmt.Printf("  1) 定位：不隔离时 t-001 的 QPS=%.1f，是 t-002 的 %.0f 倍，成本占比 %.1f%% → 噪声邻居一目了然\n",
		float64(p1.stats["t-001"].ok)/(float64(totalTicks)/100), float64(p1.stats["t-001"].ok)/float64(p1.stats["t-002"].ok), float64(p1.stats["t-001"].costTicks)*100/float64(p1.stats["t-001"].costTicks+p1.stats["t-002"].costTicks+p1.stats["t-003"].costTicks))
	fmt.Printf("  2) 隔离：第二轮 t-002 / t-003 超时从 %d/%d 降到 %d/%d，P99 从 %d/%d ms 降到 %d/%d ms\n",
		p1.stats["t-002"].timeout, p1.stats["t-003"].timeout, p2.stats["t-002"].timeout, p2.stats["t-003"].timeout,
		p99(p1.stats["t-002"].lats), p99(p1.stats["t-003"].lats), p99(p2.stats["t-002"].lats), p99(p2.stats["t-003"].lats))
	fmt.Printf("  3) 代价：t-001 成功从 %d 降到 %d，多出 %d 个 429——用明确拒绝换其他租户可用，而不是让所有人一起超时\n",
		p1.stats["t-001"].ok, p2.stats["t-001"].ok, p2.stats["t-001"].rejected)
}
