// 58 章概论：八件事各用一组固定输入复算一遍，输入写死、无随机、不读系统时间。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ---------- [1] ADR 体检：查编号唯一、状态合法、必填段齐全、替代指向有效。

type adr struct {
	num, by             int
	title, status, body string
}

func adrCheck(as []adr) (fails, warns int) {
	nums := map[int]bool{}
	for _, a := range as {
		nums[a.num] = true
	}
	seen := map[int]bool{}
	valid := map[string]bool{"proposed": true, "accepted": true, "superseded": true, "deprecated": true}
	for _, a := range as {
		if seen[a.num] {
			fails++
			continue
		}
		seen[a.num] = true
		bad := !valid[a.status]
		for _, s := range []string{"背景", "决策", "后果", "替代方案"} {
			if strings.Contains(a.body, "## "+s) {
				continue
			}
			if s == "替代方案" && a.status == "proposed" {
				warns++
			} else {
				bad = true
			}
		}
		if a.status == "superseded" && (a.by == 0 || !nums[a.by]) {
			bad = true
		}
		if a.status != "superseded" && a.by != 0 {
			bad = true
		}
		if bad {
			fails++
		}
	}
	return fails, warns
}

// ---------- [2] 技术债排序：score = 月利息 × 敞口 × (1 + 账龄/24) ÷ 本金。

type debt struct {
	name                string
	principal, interest float64
	exposure, age       int
}

func (d debt) score() float64 {
	return d.interest * float64(d.exposure) * (1 + float64(d.age)/24) / d.principal
}

func debtPlan() (top string, topScore float64, picked int, spent, saved float64) {
	debts := []debt{
		{"支付回调重复扣款", 8, 3, 5, 18},
		{"集成测试 flaky", 5, 2, 4, 12},
		{"配置漂移", 3, 1.5, 3, 6},
		{"鉴权模型双轨", 20, 4, 4, 30},
		{"缺少 runbook", 4, 1, 2, 20},
		{"单体模块边界混乱", 60, 6, 3, 40},
	}
	sort.Slice(debts, func(i, j int) bool { return debts[i].score() > debts[j].score() })
	budget := 40.0
	for _, d := range debts {
		if spent+d.principal <= budget {
			spent += d.principal
			saved += d.interest * 3 // 一个季度三个月
			picked++
		}
	}
	return debts[0].name, debts[0].score(), picked, spent, saved
}

// ---------- [3] 评审材料检查：问题、3 个带数字的 NFR、2 个备选、决策、回滚、owner。

type design struct {
	title        string
	problem      bool
	nfrs         map[string]string
	alternatives int
	decision     bool
	rollback     bool
	owner        string
}

func reviewCheck(d design) (fails, warns int) {
	numbers := 0
	for _, v := range d.nfrs {
		if strings.ContainsAny(v, "0123456789") {
			numbers++
		}
	}
	if !d.problem {
		fails++
	}
	if numbers < 3 {
		fails++
	}
	if d.alternatives < 2 {
		fails++
	}
	if !d.decision {
		fails++
	}
	if !d.rollback {
		fails++
	}
	if d.owner == "" {
		warns++
	}
	return fails, warns
}

// ---------- [4] 演进路线图：依赖、容量 10 人周、价值从高到低装波次。

type planItem struct {
	name          string
	deps          []string
	effort, value int
}

func roadmap() (waves [][2]int, violations, total int) {
	items := []planItem{
		{"抽取订单域", nil, 6, 5},
		{"统一入口网关", nil, 4, 3},
		{"可观测性统一", nil, 3, 2},
		{"订单库拆分", []string{"抽取订单域"}, 5, 5},
		{"消息队列迁移", []string{"抽取订单域", "统一入口网关"}, 4, 4},
		{"灰度发布平台", []string{"统一入口网关"}, 4, 3},
		{"旧单体下线", []string{"订单库拆分", "消息队列迁移"}, 3, 5},
	}
	for _, it := range items {
		total += it.effort
	}
	capacity, done := 10, map[string]bool{}
	waveOf := map[string]int{}
	pending := items
	for wave := 1; len(pending) > 0; wave++ {
		var ready, next []planItem
		for _, it := range pending {
			ok := true
			for _, d := range it.deps {
				ok = ok && done[d]
			}
			if ok {
				ready = append(ready, it)
			} else {
				next = append(next, it)
			}
		}
		if len(ready) == 0 {
			break
		}
		sort.Slice(ready, func(i, j int) bool { return ready[i].value > ready[j].value })
		used := 0
		for _, it := range ready {
			if used+it.effort > capacity && used > 0 {
				next = append(next, it)
				continue
			}
			used += it.effort
			done[it.name] = true
			waveOf[it.name] = wave
		}
		waves = append(waves, [2]int{used, capacity})
		pending = next
	}
	for _, it := range items {
		for _, d := range it.deps {
			if waveOf[it.name] <= waveOf[d] {
				violations++
			}
		}
	}
	return waves, violations, total
}

// ---------- [5] 技术选型门禁：九项证据、书面豁免、补齐工作日。

var gates = []struct {
	key, name string
	days      int
}{
	{"problem", "问题定义", 1}, {"candidates", "候选长名单", 3}, {"veto", "否决项", 2},
	{"poc", "POC", 10}, {"security", "安全评审", 3}, {"legal", "法务与采购", 5},
	{"exit", "退出计划", 2}, {"adr", "决策记录", 1}, {"budget", "预算", 1},
}

type selection struct {
	candidates int
	done       map[string]bool
	waivers    map[string]string
	today      string
}

func (s selection) passed(k string) bool {
	if k == "candidates" {
		return s.candidates >= 3
	}
	return s.done[k]
}

func (s selection) waived(k string) bool { return s.waivers[k] >= s.today }

func selectionGate(s selection) (blocked, days int) {
	for _, g := range gates {
		if s.waived(g.key) || s.passed(g.key) {
			continue
		}
		blocked++
		days += g.days
	}
	return blocked, days
}

// ---------- [6] 架构设计：等权求和 vs 先过硬门槛再按优先级。

type alt struct {
	name                                         string
	perf, avail, cost, effort, simple, secu, ext int
}

func (a alt) total() int {
	return a.perf + a.avail + a.cost + a.effort + a.simple + a.secu + a.ext
}

func designChoice() (string, int, string) {
	alts := []alt{
		{"A 直接用 MySQL 单库", 2, 2, 5, 5, 5, 3, 1},
		{"B MySQL 主从 + 缓存", 4, 3, 4, 3, 3, 3, 3},
		{"C 分库分表 + 单元化", 5, 5, 2, 1, 1, 3, 5},
	}
	best := alts[0]
	for _, a := range alts[1:] {
		if a.total() > best.total() {
			best = a
		}
	}
	var cand []alt
	for _, a := range alts {
		if a.perf >= 4 && a.avail >= 3 {
			cand = append(cand, a)
		}
	}
	sort.Slice(cand, func(i, j int) bool {
		if cand[i].ext != cand[j].ext {
			return cand[i].ext > cand[j].ext
		}
		return cand[i].cost < cand[j].cost
	})
	return best.name, best.total(), cand[0].name
}

// ---------- [7] 重构三式：筛影响面、按性质分组、每阶段 ≤ 12 周。

type refactorItem struct {
	name            string
	kind            string
	impact, urgency int
	weeks           int
}

func refactorPhases() (kept, dropped int, weeks []int, maxWeeks int) {
	const limit = 12
	items := []refactorItem{
		{"核心库单点，主库挂即全站不可用", "救火", 5, 5, 3},
		{"大促前扩容（机器 + 连接池）", "救火", 5, 4, 2},
		{"慢查询打满 DB，接口 P99 3s", "救火", 4, 5, 2},
		{"把日志/监控切到公司公共组件", "优化", 3, 2, 4},
		{"接口超时与重试参数统一", "优化", 3, 3, 3},
		{"缓存 key 规范与容量治理", "优化", 2, 2, 4},
		{"订单服务从单体拆出", "重构", 4, 2, 10},
		{"用户中心服务化", "重构", 3, 1, 8},
		{"前端 BFF 收敛", "重构", 2, 1, 6},
		{"换一个更漂亮的监控大屏", "优化", 1, 1, 4},
	}
	keptItems := make([]refactorItem, 0, len(items))
	for _, it := range items {
		if it.impact < 2 {
			dropped++
		} else {
			keptItems = append(keptItems, it)
		}
	}
	kept = len(keptItems)
	rank := map[string]int{"救火": 0, "优化": 1, "重构": 2}
	sort.Slice(keptItems, func(i, j int) bool {
		a, b := keptItems[i], keptItems[j]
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
	curWeeks, curKind := 0, ""
	for _, it := range keptItems {
		if curKind == "" {
			curKind = it.kind
		}
		if it.kind != curKind || curWeeks+it.weeks > limit {
			if curWeeks > 0 {
				weeks = append(weeks, curWeeks)
				if curWeeks > maxWeeks {
					maxWeeks = curWeeks
				}
			}
			curWeeks, curKind = 0, it.kind
		}
		curWeeks += it.weeks
	}
	if curWeeks > 0 {
		weeks = append(weeks, curWeeks)
		if curWeeks > maxWeeks {
			maxWeeks = curWeeks
		}
	}
	return kept, dropped, weeks, maxWeeks
}

// ---------- [8] 伤害值：每处 log₂(修改行数 + 1) 再求和。

func harm() [4]float64 {
	hunks := [][]int{
		{1, 1},             // f1 优惠券：两处各 1 行
		{1, 3},             // f2 税：两处 1 行 + 3 行
		{15},               // f3 物流费：一处 15 行
		{5, 1, 1, 1, 1, 1}, // f4 风控打点：import 5 行 + 五个 1 行钩子
	}
	var out [4]float64
	for i, hs := range hunks {
		for _, n := range hs {
			out[i] += math.Log2(float64(n) + 1)
		}
	}
	return out
}

func main() {
	// [1] ADR 实践：6 篇记录，3 条 FAIL、1 条 WARN。
	full := "## 背景\nx\n## 决策\nx\n## 后果\nx\n## 替代方案\nx"
	adrs := []adr{
		{1, 0, "消息队列选 Kafka", "accepted", full},
		{2, 0, "缓存改用 Redis Cluster", "accepted", "## 背景\nx\n## 决策\nx\n## 替代方案\nx"},
		{3, 0, "旧网关下线", "superseded", full},
		{4, 0, "数据库分库分表", "accepted", full},
		{4, 0, "重复编号", "proposed", ""},
		{5, 0, "支付网关换供应商", "proposed", "## 背景\nx\n## 决策\nx\n## 后果\nx"},
	}
	fails, warns := adrCheck(adrs)
	fmt.Printf("[1] ADR 实践：%d 篇记录体检，FAIL %d，WARN %d（缺后果 / 替代指向无效 / 编号重复 / 草稿缺替代方案）\n", len(adrs), fails, warns)

	// [2] 技术债管理：按 score 排序，40 人日预算装前五条。
	name, top, picked, spent, saved := debtPlan()
	fmt.Printf("[2] 技术债管理：最高分「%s」%.2f；40 人日预算装下 %d 条、用掉 %.0f；季度少损失 %.1f 人日，回本约 %.1f 个月\n",
		name, top, picked, spent, saved, spent/(saved/3))

	// [3] 架构评审：两份材料，一份过、一份 FAIL 3 / WARN 1。
	good := design{"订单服务读写分离", true,
		map[string]string{"P99": "120ms", "QPS": "8000", "可用性": "99.95%"}, 3, true, true, "order-team"}
	weak := design{"缓存换成 Redis Cluster", true,
		map[string]string{"QPS": "更高"}, 1, true, false, ""}
	gf, _ := reviewCheck(good)
	wf, ww := reviewCheck(weak)
	fmt.Printf("[3] 架构评审：%s FAIL %d；%s FAIL %d / WARN %d（带数字 NFR 0 个、备选 1 个、缺回滚、无 owner）\n",
		good.title, gf, weak.title, wf, ww)

	// [4] 演进路线图：7 项 29 人周排成 3 波，依赖违例 0。
	waves, violations, total := roadmap()
	parts := make([]string, len(waves))
	for i, w := range waves {
		parts[i] = fmt.Sprintf("%d/%d", w[0], w[1])
	}
	fmt.Printf("[4] 演进路线图：7 项 %d 人周 → %d 波（%s），依赖违例 %d\n", total, len(waves), strings.Join(parts, "、"), violations)

	// [5] 技术选型：两份选型，一份 9 道门全过，一份未过 3 道、差 7 个工作日。
	all := map[string]bool{"problem": true, "veto": true, "poc": true, "security": true,
		"legal": true, "exit": true, "adr": true, "budget": true}
	goodSel := selection{candidates: 4, done: all, today: "2026-12-17"}
	half := map[string]bool{"problem": true, "poc": true, "security": true, "adr": true, "budget": true}
	badSel := selection{candidates: 1, done: half,
		waivers: map[string]string{"legal": "2027-01-31"}, today: "2026-12-17"}
	gb, _ := selectionGate(goodSel)
	bb, bd := selectionGate(badSel)
	fmt.Printf("[5] 技术选型：消息队列选型 未过 %d 道门；缓存中间件选型 未过 %d 道门，还差 %d 个工作日（约 %d 周）\n", gb, bb, bd, (bd+4)/5)

	// [6] 架构设计流程：同一组七维评分，两种选法选出两个方案。
	bestName, bestTotal, gateName := designChoice()
	fmt.Printf("[6] 架构设计流程：等权求和选 %s（总分 %d）；先过硬门槛（性能≥4、可用性≥3）再按可扩展性选 %s\n",
		bestName, bestTotal, gateName)

	// [7] 重构三式：10 条问题筛成 9 条，排成 5 个阶段。
	kept, dropped, weeks, maxWeeks := refactorPhases()
	ws := make([]string, len(weeks))
	for i, w := range weeks {
		ws[i] = fmt.Sprintf("%d", w)
	}
	fmt.Printf("[7] 重构三式：10 条问题 → 保留 %d、打回 %d；%d 个阶段（%s 周），最长 %d 周 ≤ 12\n",
		kept, dropped, len(weeks), strings.Join(ws, "/"), maxWeeks)

	// [8] 架构优劣判据：四个功能的伤害值。
	h := harm()
	fmt.Printf("[8] 架构优劣判据：伤害值 f1 %.2f / f2 %.2f / f3 %.2f / f4 %.2f（f4 改 10 行比 f3 的 15 行更伤）\n",
		h[0], h[1], h[2], h[3])
}
