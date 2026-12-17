package main

import (
	"fmt"
	"sort"
)

// 七个维度 1–5 分，5 分最好：性能 / 可用性 / 成本 / 投入 / 复杂度 / 安全 / 可扩展。
type alt struct {
	name                                         string
	perf, avail, cost, effort, simple, secu, ext int
}

func (a alt) total() int {
	return a.perf + a.avail + a.cost + a.effort + a.simple + a.secu + a.ext
}

func main() {
	alts := []alt{
		{"A 直接用 MySQL 单库", 2, 2, 5, 5, 5, 3, 1},
		{"B MySQL 主从 + 缓存", 4, 3, 4, 3, 3, 3, 3},
		{"C 分库分表 + 单元化", 5, 5, 2, 1, 1, 3, 5},
	}
	fmt.Println("方法一：数优点（等权求和）")
	best := alts[0]
	for _, a := range alts[1:] {
		if a.total() > best.total() {
			best = a
		}
	}
	fmt.Printf("  -> 选 %s（总分 %d）\n", best.name, best.total())
	fmt.Println("方法二：先过硬门槛（性能≥4、可用性≥3），再按优先级比")
	var cand []alt
	for _, a := range alts {
		if a.perf >= 4 && a.avail >= 3 {
			cand = append(cand, a)
			fmt.Printf("  %-24s 通过\n", a.name)
		} else {
			fmt.Printf("  %-24s 淘汰\n", a.name)
		}
	}
	sort.Slice(cand, func(i, j int) bool {
		if cand[i].ext != cand[j].ext {
			return cand[i].ext > cand[j].ext // 优先级 1：可扩展高的在前
		}
		return cand[i].cost < cand[j].cost // 优先级 2：同分时成本低的在前
	})
	fmt.Printf("  -> 选 %s\n", cand[0].name)
}
