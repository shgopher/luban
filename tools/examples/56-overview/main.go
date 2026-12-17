package main

import "fmt"

// blastRadius：爆炸半径的上限 = 注入比例 × 流量 × 时长。
func blastRadius(qps, pct, seconds int) int {
	return qps * pct / 100 * seconds
}

// steadyVerdict：错误率（单位 0.1%）对照假设线与中止线，给出成立 / 不成立 / 中止。
func steadyVerdict(rate, hypothesis, abort int) string {
	switch {
	case rate > abort:
		return "中止"
	case rate > hypothesis:
		return "不成立"
	default:
		return "成立"
	}
}

// drillVerdict：实际耗时 ≤ 目标为 PASS；≤ 目标 1.5 倍为 WARN；否则 FAIL。
func drillVerdict(actual, target int) string {
	switch {
	case actual <= target:
		return "PASS"
	case actual*2 <= target*3:
		return "WARN"
	default:
		return "FAIL"
	}
}

// escalationAck：每层等 timebox 分钟；返回第一个有人接手的分钟数与层名。
// acks 为 -1 表示这一层始终没有接手。
func escalationAck(timebox int, names []string, acks []int) (int, string) {
	firstMinute, firstWho := -1, ""
	for i, name := range names {
		pageAt := i * timebox
		if acks[i] < pageAt {
			continue
		}
		if firstMinute < 0 || acks[i] < firstMinute {
			firstMinute, firstWho = acks[i], name
		}
	}
	return firstMinute, firstWho
}

type alertSample struct {
	name       string
	firesWeek  int
	actionable int // 触发后确实需要动作的百分比
}

// alertNoise：一条告警一周里“响了但不需要动作”的次数。
func alertNoise(a alertSample) float64 {
	return float64(a.firesWeek) * float64(100-a.actionable) / 100
}

// incidentCost：每分钟失败笔数与止血前的累计失败笔数。
func incidentCost(reqPerMin, failPct, bleedMin int) (int, int) {
	perMin := reqPerMin * failPct / 100
	return perMin, perMin * bleedMin
}

type reviewSample struct {
	items      int // 合格行动项数
	types      int // 覆盖 prevent / detect / mitigate 的类型数
	timepoints int // 带数字的时间点个数
	blameWords int // 指责词出现次数
}

// postmortemScore：行动项 50 + 覆盖 20 + 时间线 15 + 无指责 15，满分 100。
func postmortemScore(r reviewSample) int {
	score := 0
	items := r.items
	if items > 5 {
		items = 5
	}
	score += items * 10
	cover := r.types * 7
	if cover > 20 {
		cover = 20
	}
	score += cover
	tp := r.timepoints
	if tp > 3 {
		tp = 3
	}
	score += tp * 5
	if r.blameWords == 0 {
		score += 15
	}
	return score
}

func main() {
	// [1] 混沌工程：10,000 QPS 的 5% 流量持续 60 秒。
	radius := blastRadius(10000, 5, 60)
	okRate := steadyVerdict(18, 20, 50)  // 1.8% vs 假设 2.0%、中止 5.0%
	badRate := steadyVerdict(60, 20, 50) // 6.0% 越过中止线
	fmt.Printf("[1] 混沌工程：10,000 QPS × 5%% × 60s → 爆炸半径上限 %d 请求；错误率 1.8%% ≤ 2.0%% → 假设%s；6.0%% > 5.0%% → %s\n",
		radius, okRate, badRate)

	// [2] 故障演练：四段实际 / 目标秒数，总耗时对照 RTO 1800 秒。
	targets := []int{120, 300, 600, 300}
	actuals := []int{90, 500, 540, 360}
	names := []string{"发现", "决策", "执行", "验证"}
	verdicts := make([]string, len(names))
	total, failCount := 0, 0
	for i := range names {
		verdicts[i] = drillVerdict(actuals[i], targets[i])
		total += actuals[i]
		if verdicts[i] == "FAIL" {
			failCount++
		}
	}
	pass := total <= 1800 && failCount == 0
	fmt.Printf("[2] 故障演练：发现 %d/%d %s、决策 %d/%d %s、执行 %d/%d %s、验证 %d/%d %s；总耗时 %ds ≤ RTO 1800s，但仍有 %d 段 FAIL → 通过=%t\n",
		actuals[0], targets[0], verdicts[0], actuals[1], targets[1], verdicts[1],
		actuals[2], targets[2], verdicts[2], actuals[3], targets[3], verdicts[3],
		total, failCount, pass)

	// [3] on-call：每层时间盒 5 分钟；primary 始终不接，secondary 第 12 分钟接手。
	minutes, who := escalationAck(5, []string{"primary", "secondary", "manager", "director"}, []int{-1, 12, -1, -1})
	fmt.Printf("[3] on-call：每层时间盒 5 分钟；primary 不接 → +5 叫 secondary → +10 叫 manager，+%d %s 接手；31 分钟 → %d 分钟，省 %d 分钟\n",
		minutes, who, minutes, 31-minutes)

	// [4] 告警治理：8 条告警的周触发与可行动率。
	alerts := []alertSample{
		{"checkout-error-budget", 12, 90},
		{"cart-5xx", 30, 60},
		{"node-cpu-high", 200, 5},
		{"disk-90", 8, 50},
		{"cert-expiry", 2, 100},
		{"mq-lag", 50, 30},
		{"login-fail-rate", 6, 80},
		{"old-service-restart", 40, 10},
	}
	fires, noise, topNoise := 0, 0.0, 0.0
	topName := ""
	for _, a := range alerts {
		n := alertNoise(a)
		fires += a.firesWeek
		noise += n
		if n > topNoise {
			topNoise, topName = n, a.name
		}
	}
	ratio := noise / float64(fires) * 100
	fmt.Printf("[4] 告警治理：8 条告警每周 %d 次 → 噪声 %.1f 次，噪声比 %.1f%%；%s 200×95%%=%.0f（噪声第一）\n",
		fires, noise, ratio, topName, topNoise)

	// [5] 事故响应：2000 笔/分、40% 失败、53 分钟止血；四段耗时对照目标 ≤5/≤5/≤30/≤30。
	perMin, failed := incidentCost(2000, 40, 53)
	targetMins := []int{5, 5, 30, 30}
	actualMins := []int{6, 9, 38, 95}
	totalMins := 0
	over := make([]int, len(actualMins))
	for i := range actualMins {
		totalMins += actualMins[i]
		over[i] = actualMins[i] - targetMins[i]
	}
	fmt.Printf("[5] 事故响应：2000 笔/分 × 40%% = %d 笔/分；止血 53 分钟 → 累计约 %d 笔失败；四段 6+9+38+95=%d 分钟，超时 %d/%d/%d/%d 分钟\n",
		perMin, failed, totalMins, over[0], over[1], over[2], over[3])

	// [6] 无指责复盘：复盘 A 与复盘 B 的得分对照 70 分关闭线。
	a := postmortemScore(reviewSample{items: 5, types: 3, timepoints: 4, blameWords: 0})
	b := postmortemScore(reviewSample{items: 1, types: 1, timepoints: 0, blameWords: 3})
	fmt.Printf("[6] 无指责复盘：复盘 A 得分 %d（≥70 通过）；复盘 B 得分 %d（<70 退回）；行动项 3–5 条，缺 owner/截止/验证不算合格\n",
		a, b)
}
