package main

import (
	"fmt"
	"sort"
)

type item struct {
	name            string // 问题
	kind            string // 救火 / 优化 / 重构
	impact, urgency int    // 影响面 / 紧急度，都是 1–5 分
	weeks           int    // 预估工期（周）
}

const phaseLimit = 12 // 一个阶段最多 12 周，约 3 个月

func main() {
	items := []item{
		{"核心库单点，主库挂即全站不可用", "救火", 5, 5, 3},
		{"大促前扩容（机器 + 连接池）", "救火", 5, 4, 2},
		{"慢查询打满 DB，接口 P99 3s", "救火", 4, 5, 2},
		{"把日志/监控切到公司公共组件", "优化", 3, 2, 4},
		{"接口超时与重试参数统一", "优化", 3, 3, 3},
		{"缓存 key 规范与容量治理", "优化", 2, 2, 4},
		{"订单服务从单体拆出", "重构", 4, 2, 10},
		{"用户中心服务化", "重构", 3, 1, 8},
		{"前端 BFF 收敛", "重构", 2, 1, 6},
		{"换一个更漂亮的监控大屏", "优化", 1, 1, 4}, // 会被打回
	}

	// ① 有的放矢：影响面小于 2 的问题不进计划
	kept := make([]item, 0, len(items))
	var dropped []string
	for _, it := range items {
		if it.impact < 2 {
			dropped = append(dropped, it.name)
		} else {
			kept = append(kept, it)
		}
	}

	// ② 按性质分组，组内紧急度高的、影响大的、工期短的在前
	rank := map[string]int{"救火": 0, "优化": 1, "重构": 2}
	sort.Slice(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if rank[a.kind] != rank[b.kind] {
			return rank[a.kind] < rank[b.kind]
		}
		if a.urgency != b.urgency {
			return a.urgency > b.urgency
		}
		if a.impact != b.impact {
			return a.impact > b.impact
		}
		return a.weeks < b.weeks
	})

	// ③ 分段：每段 ≤ 12 周；换一类问题、或再加就超 12 周时另起一段
	type phase struct {
		kind  string
		items []item
		weeks int
	}
	var phases []phase
	for _, it := range kept {
		last := len(phases) - 1
		if last < 0 || phases[last].kind != it.kind || phases[last].weeks+it.weeks > phaseLimit {
			phases = append(phases, phase{kind: it.kind})
			last++
		}
		phases[last].items = append(phases[last].items, it)
		phases[last].weeks += it.weeks
	}

	fmt.Printf("候选 %d 条 → 保留 %d 条，打回 %d 条: %v\n", len(items), len(kept), len(dropped), dropped)
	maxWeeks := 0
	for i, p := range phases {
		fmt.Printf("阶段 %d（%d 周，%s）\n", i+1, p.weeks, p.kind)
		for _, it := range p.items {
			fmt.Printf("   [%s] %-20s 影响 %d 紧急 %d 工期 %d 周\n", it.kind, it.name, it.impact, it.urgency, it.weeks)
		}
		if p.weeks > maxWeeks {
			maxWeeks = p.weeks
		}
	}
	fmt.Printf("校验：阶段数 %d，最长 %d 周（上限 %d）\n", len(phases), maxWeeks, phaseLimit)
}
