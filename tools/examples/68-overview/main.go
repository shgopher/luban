// 第 68 章 风控 · 六道决策：把 68.1–68.6 每一节原理版的同一组输入搬进一个程序。
// 只用 Go 标准库：不读文件、不连数据库、不取当前时间、不发网络请求。
package main

import (
	"fmt"
	"sort"
	"strings"
)

func main() {
	fmt.Println("第 68 章 风控 · 六道决策（与 68.1–68.6 每节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1]  " + decide1Latency())
	fmt.Println("[2]  " + decide2RuleEngine())
	fmt.Println("[3]  " + decide3FeatureWindow())
	fmt.Println("[4]  " + decide4ListMatch())
	fmt.Println("[5]  " + decide5DeviceFingerprint())
	fmt.Println("[6]  " + decide6Threshold())
	fmt.Println()
	fmt.Println("六行都来自同一套输入：从六段流水线到成本阈值，把“怎么判”和“判得准不准”连成一条线。")
}

// ---------- 68.1 风控系统架构：分段 deadline 手算样本 ----------

type budgetSegment struct {
	name  string
	value float64
	limit float64
}

// decideWithDeadline 按 68.1 原理版的规则：某段超过分段 deadline 就降级；
// 模型段（最后一段）超时只等 60ms，再花 3ms 走规则兜底。
func decideWithDeadline(segs []budgetSegment, deadline bool) (total float64, degraded, modelTimeout bool) {
	total = 7.0 // 固定开销：参数校验 1 + 决策落库 6
	for i, s := range segs {
		if deadline && s.value > s.limit {
			degraded = true
			if i == len(segs)-1 {
				modelTimeout = true
				total += s.limit + 3.0 // 模型超时 → 规则兜底 +3ms
			} else {
				total += s.limit
			}
			continue
		}
		total += s.value
	}
	return total, degraded, modelTimeout
}

func decide1Latency() string {
	// 与 68.1-latency 的手算样本同一组：指纹 3.1 + 名单 1.4 + 规则 4.2 + 模型 85.0 + 固定 7.0。
	segs := []budgetSegment{
		{"设备指纹", 3.1, 8},
		{"名单", 1.4, 5},
		{"规则", 4.2, 12},
		{"模型", 85.0, 60},
	}
	noDL, _, _ := decideWithDeadline(segs, false)
	withDL, degraded, modelTimeout := decideWithDeadline(segs, true)
	// 68.1-riskbudget 的六段静态 P99 之和：1+2+8+5+25+6。
	staticSum := 1 + 2 + 8 + 5 + 25 + 6
	return fmt.Sprintf("风控系统架构：手算样本 固定7.0+指纹3.1+名单1.4+规则4.2+模型85.0 → 无分段deadline %.1fms（>100ms预算）；分段deadline %.1fms（模型60.0+3.0兜底，降级=%v，模型超时=%v）；六段静态P99合计=%dms≤100ms",
		noDL, withDL, degraded, modelTimeout, staticSum)
}

// ---------- 68.2 规则引擎：优先级排序 + 命中短路 ----------

type riskRequest struct {
	amount    int
	newDevice bool
	black     bool
}

type ruleDef struct {
	id       string
	name     string
	priority int
	action   string
	match    func(riskRequest) bool
}

func decide2RuleEngine() string {
	// 故意不按优先级定义，和 68.2 原理版一致：先排序再匹配。
	rules := []ruleDef{
		{"R3", "单笔超限", 30, "reject", func(r riskRequest) bool { return r.amount > 50000 }},
		{"R1", "黑名单", 10, "reject", func(r riskRequest) bool { return r.black }},
		{"R4", "新设备大额", 40, "verify", func(r riskRequest) bool { return r.newDevice && r.amount > 10000 }},
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].priority < rules[j].priority })

	req := riskRequest{amount: 60000, newDevice: true}
	var checked []string
	hit, action := "", "pass"
	for _, ru := range rules {
		checked = append(checked, ru.id)
		if ru.match(req) {
			hit, action = ru.id, ru.action
			break // 高优先级命中即返回，后面的 R4 不再评估
		}
	}
	return fmt.Sprintf("规则引擎：请求 amount=60000 newDevice=true black=false → 检查顺序=%s；命中=%s（单笔超限，优先级30）→ %s，短路；R4 条件也成立但被短路未检查",
		strings.Join(checked, "→"), hit, action)
}

// ---------- 68.3 实时特征与决策：事件时间 5 分钟滑动窗口 ----------

type featureEvent struct {
	ts, amount int // 事件时间（秒）、金额（元）
}

func windowStats(events []featureEvent, now, win int, leftClosed bool) (count, sum int) {
	for _, e := range events {
		if e.ts > now {
			continue // 未来事件不进窗口
		}
		age := now - e.ts
		if age < win || (leftClosed && age == win) {
			count++
			sum += e.amount
		}
	}
	return count, sum
}

func decide3FeatureWindow() string {
	// 与 68.3-featurewin 同一组事件：0/60/120/240/300 秒五笔，另有 600 秒未来事件。
	now, win := 300, 300
	events := []featureEvent{{0, 100}, {60, 200}, {120, 300}, {240, 400}, {300, 500}, {600, 900}}
	cnt, sum := windowStats(events, now, win, true)
	verdict := "不触发"
	if cnt > 5 || sum > 1000 {
		verdict = "触发频次规则"
	}
	badCnt, badSum := 0, 0
	for _, e := range events {
		if now-e.ts <= win { // 故意漏掉 ts<=now：把 600 秒的未来事件算进来
			badCnt++
			badSum += e.amount
		}
	}
	openCnt, openSum := windowStats(events, now, win, false) // 左边界改成开区间
	return fmt.Sprintf("实时特征与决策：now=300 window=300 → 窗口[0,300] 笔数=%d 金额=%d（判据 笔数>5 或 金额>1000 → %s）；对照 漏 ts<=now 笔数=%d 金额=%d；左边界开区间 笔数=%d 金额=%d",
		cnt, sum, verdict, badCnt, badSum, openCnt, openSum)
}

// ---------- 68.4 名单与画像：黑 > 白 > 灰 > 规则，过期不生效 ----------

type listEntry struct {
	evidence string
	expire   int // 以“距 now 的小时数”存有效期，正数未过期、负数已过期
}

func listHit(m map[string]listEntry, key string) bool {
	e, ok := m[key]
	return ok && e.expire > 0 // 过期条目当不存在，等后台清理
}

func matchList(black, white, grey map[string]listEntry, user, device, ip string) string {
	switch {
	case listHit(black, user) || listHit(black, device):
		return "命中黑名单 → 直接拒绝"
	case listHit(white, user):
		return "命中白名单 → 放行（跳过后续规则）"
	case listHit(grey, ip):
		return "命中灰名单 → 降额或加验证"
	default:
		return "未命中名单 → 进入规则引擎"
	}
}

func decide4ListMatch() string {
	// 与 68.4-listmatch 同一组名单：u1001 黑、u2001 白、ip-10.0.0.7 灰未过期、ip-10.0.0.8 灰已过期。
	black := map[string]listEntry{"u1001": {"order=O-1001", 90 * 24}}
	white := map[string]listEntry{"u2001": {"merchant=M-88", 30 * 24}}
	grey := map[string]listEntry{
		"ip-10.0.0.7": {"rule=R12", 7 * 24},
		"ip-10.0.0.8": {"rule=R12", -1}, // 已过期，当不存在
	}
	reqs := []struct{ user, device, ip string }{
		{"u1001", "dev-1234", "ip-10.0.0.7"},
		{"u2001", "dev-5678", "ip-10.0.0.7"},
		{"u3003", "dev-9abc", "ip-10.0.0.7"},
		{"u3003", "dev-9abc", "ip-10.0.0.8"},
	}
	var parts []string
	for _, r := range reqs {
		parts = append(parts, fmt.Sprintf("%s/%s/%s %s", r.user, r.device, r.ip, matchList(black, white, grey, r.user, r.device, r.ip)))
	}
	return "名单与画像：4 条请求 → " + strings.Join(parts, "；")
}

// ---------- 68.5 设备指纹：Jaccard 相似度 + 并查集聚簇 ----------

func jaccard(a, b map[string]bool) float64 {
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func find(parent []int, x int) int {
	for parent[x] != x {
		parent[x] = parent[parent[x]]
		x = parent[x]
	}
	return x
}

func decide5DeviceFingerprint() string {
	// 与 68.5-devfp/principle 同一组 4 台设备、同一批信号和阈值 0.60。
	names := []string{"d1", "d2", "d3", "d4"}
	devices := []map[string]bool{
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "字体:12": true, "Canvas:9f2c": true},
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "字体:12": true, "Canvas:9f2c": true, "UA:131": true},
		{"机型:B08": true, "系统:16.2": true, "时区:UTC+8": true, "字体:20": true, "传感器:7": true},
		{"机型:A17": true, "系统:16.2": true, "时区:UTC+8": true, "UA:131": true},
	}
	const threshold = 0.60
	parent := []int{0, 1, 2, 3}
	var pairs []string
	for i := range devices {
		for j := i + 1; j < len(devices); j++ {
			s := jaccard(devices[i], devices[j])
			rel := "不连边"
			if s >= threshold {
				rel = "连边"
				if ri, rj := find(parent, i), find(parent, j); ri != rj {
					parent[ri] = rj
				}
			}
			pairs = append(pairs, fmt.Sprintf("%s-%s=%.2f(%s)", names[i], names[j], s, rel))
		}
	}
	seen := map[int]bool{}
	var clusters []string
	cluster := 0
	for i, name := range names {
		if root := find(parent, i); !seen[root] {
			seen[root] = true
			cluster++
			members := []string{name}
			for j := i + 1; j < len(names); j++ {
				if find(parent, j) == root {
					members = append(members, names[j])
				}
			}
			clusters = append(clusters, fmt.Sprintf("簇%d=%s", cluster, strings.Join(members, " ")))
		}
	}
	return fmt.Sprintf("设备指纹：4 台设备阈值=%.2f → 6 对相似度 %s；并查集聚簇 %s",
		threshold, strings.Join(pairs, "、"), strings.Join(clusters, "，"))
}

// ---------- 68.6 误杀与漏杀的权衡：4 档阈值按成本选最低 ----------

type riskSample struct {
	score float64
	bad   bool
}

func decide6Threshold() string {
	// 与 68.6-threshold/principle 同一组 10 个样本（8 好 + 2 坏）与单价：误杀 20 元、漏杀 300 元。
	samples := []riskSample{
		{0.15, false}, {0.25, false}, {0.35, false}, {0.45, false},
		{0.55, false}, {0.65, false}, {0.75, false}, {0.85, false},
		{0.50, true}, {0.80, true},
	}
	const cfp, cfn = 20.0, 300.0
	bestT, bestCost := 0.0, -1.0
	var rows []string
	for _, t := range []float64{0.30, 0.50, 0.70, 0.90} {
		fp, fn, passed := 0, 0, 0
		for _, s := range samples {
			flagged := s.score >= t
			if flagged && !s.bad {
				fp++
			}
			if !flagged && s.bad {
				fn++
			}
			if !flagged {
				passed++
			}
		}
		cost := float64(fp)*cfp + float64(fn)*cfn
		rows = append(rows, fmt.Sprintf("t=%.2f FP=%d FN=%d 通过率=%d%% 成本=%.0f", t, fp, fn, 100*passed/len(samples), cost))
		if bestCost < 0 || cost < bestCost {
			bestT, bestCost = t, cost
		}
	}
	return fmt.Sprintf("误杀与漏杀的权衡：10 个样本（8 好 2 坏，误杀20元/漏杀300元） → %s → 最低成本阈值=%.2f 成本=%.0f",
		strings.Join(rows, "；"), bestT, bestCost)
}
