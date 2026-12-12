// 原理版：给定“模块 → 工程师 → 贡献行数”，算出知识集中度的三个数。
// 行数只是权重的代理，真实项目可换成 commit 数或最近 12 个月的改动行数。
package main

import (
	"fmt"
	"sort"
)

type mod struct {
	name  string
	owner map[string]float64 // 工程师 → 贡献行数
}

func (m mod) total() float64 {
	var s float64
	for _, v := range m.owner {
		s += v
	}
	return s
}

// shares 把贡献行数换成份额（0~1）。份额加起来等于 1。
func (m mod) shares() map[string]float64 {
	out := map[string]float64{}
	t := m.total()
	for k, v := range m.owner {
		out[k] = v / t
	}
	return out
}

func (m mod) top() (string, float64) {
	best, bv := "", 0.0
	for k, v := range m.shares() {
		if v > bv {
			best, bv = k, v
		}
	}
	return best, bv
}

// hhi 是份额平方和：1 = 一人独占，越接近 0 越分散。
func (m mod) hhi() float64 {
	var h float64
	for _, s := range m.shares() {
		h += s * s
	}
	return h
}

// maintainableWithout：抽掉 gone 里的人后，模块里还有人的份额 ≥ 10% 就算有人能维护。
func (m mod) maintainableWithout(gone map[string]bool) bool {
	for k, s := range m.shares() {
		if !gone[k] && s >= 0.10 {
			return true
		}
	}
	return false
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func main() {
	mods := []mod{
		{"订单", map[string]float64{"A": 8000, "B": 2000, "C": 500}},
		{"支付", map[string]float64{"A": 6000, "C": 1000}},
		{"结算", map[string]float64{"B": 5000}},
		{"库存", map[string]float64{"C": 4000, "D": 1500}},
		{"网关", map[string]float64{"D": 3000, "E": 800, "A": 400}},
		{"报表", map[string]float64{"E": 2500}},
	}

	fmt.Println("【一】每个模块的第一责任人占比与 HHI")
	fmt.Printf("%-6s %8s %8s %8s %8s\n", "模块", "总行数", "第一人", "占比", "HHI")
	for _, m := range mods {
		n, s := m.top()
		fmt.Printf("%-6s %8.0f %8s %7.1f%% %8.2f\n", m.name, m.total(), n, s*100, m.hhi())
	}

	// 全局按总贡献排序，逐个抽掉
	global := map[string]float64{}
	for _, m := range mods {
		for k, v := range m.owner {
			global[k] += v
		}
	}
	type kv struct {
		k string
		v float64
	}
	var people []kv
	for k, v := range global {
		people = append(people, kv{k, v})
	}
	sort.Slice(people, func(i, j int) bool { return people[i].v > people[j].v })

	fmt.Println("\n【二】抽掉贡献最大的前 k 个人，还剩几个模块有人能维护（共 6 个）")
	gone := map[string]bool{}
	for k := 1; k <= 3; k++ {
		gone[people[k-1].k] = true
		alive := 0
		var lost []string
		for _, m := range mods {
			if m.maintainableWithout(gone) {
				alive++
			} else {
				lost = append(lost, m.name)
			}
		}
		fmt.Printf("抽掉 %d 人（%v）：剩 %d/6 可维护，失去 %v\n", k, keys(gone), alive, lost)
	}

	fmt.Println("\n【三】单点模块：第一人占比 ≥ 80%")
	single := 0
	var singleLines, totalLines float64
	for _, m := range mods {
		totalLines += m.total()
		if _, s := m.top(); s >= 0.80 {
			single++
			singleLines += m.total()
			fmt.Printf("  %-6s 第一人占 %.1f%%\n", m.name, s*100)
		}
	}
	fmt.Printf("单点模块 %d/6 个，承载 %.0f/%.0f 行 = %.1f%% 的代码\n",
		single, singleLines, totalLines, singleLines/totalLines*100)

	// 知识传递的时间账：下面四个数是待代入的示例假设，不是实测
	const (
		questionsPerWeek = 5.0  // 新人前 3 个月每周被阻塞的问题数
		waitHours        = 4.0  // 每个问题平均等 owner 有空的时间
		onboardWeeks     = 12.0 // 上手期
		docPerModHours   = 16.0 // 给一个模块补“决策 + 运行手册 + 坑”的工时
	)
	waitPerNewcomer := questionsPerWeek * onboardWeeks * waitHours
	fmt.Println("\n【四】一个新人前 12 周被阻塞的等待（假设：每周 5 问、每问等 4 小时）")
	fmt.Printf("等待总时长 %.0f 小时\n", waitPerNewcomer)

	fmt.Println("\n【五】补一个模块的文档：1 个新人的时间账")
	saved := waitPerNewcomer * 0.5 // 假设补文档后阻塞时间减半
	fmt.Printf("投入 %.0f 小时，省 %.0f 小时，净 %+.0f 小时；盈亏平衡需要 %.2f 个新人\n",
		docPerModHours, saved, saved-docPerModHours, docPerModHours/saved)
}
