// 68.7 原理版：6 条风控线索按「同主体 + 创建后 30 分钟内」聚成 4 个案件，
// 再把 C1 走一遍 认领 → 处置 → 申诉 → 复核 → 回滚，最后按一个固定时刻算 SLA 与翻案率。
package main

import (
	"fmt"
	"time"
)

type signal struct {
	at      time.Time
	subject string
	source  string // rule / device / list
	action  string // freeze / verify / deny
}

type caseRec struct {
	id       int
	subject  string
	openedAt time.Time
	lastAt   time.Time
	signals  []signal
	status   string
	assignee string
	actions  int // 生效中的处置动作数
}

func main() {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 19, h, m, 0, 0, time.UTC) }
	signals := []signal{
		{at(10, 0), "u1001", "rule", "freeze"},
		{at(10, 2), "u1001", "device", "verify"},
		{at(10, 5), "u1002", "list", "verify"},
		{at(10, 7), "u1003", "rule", "deny"},
		{at(10, 20), "u1001", "rule", "freeze"},
		{at(11, 30), "u1001", "list", "deny"},
	}

	// 1. 聚合：同主体，且距案件创建时间不超过 30 分钟，就并入已有案件；否则新开一个。
	const window = 30 * time.Minute
	var cases []*caseRec
	for _, s := range signals {
		var hit *caseRec
		for _, c := range cases {
			if c.subject == s.subject && s.at.Sub(c.openedAt) <= window {
				hit = c
				break
			}
		}
		if hit == nil {
			hit = &caseRec{id: len(cases) + 1, subject: s.subject, openedAt: s.at, status: "pending"}
			cases = append(cases, hit)
		}
		hit.signals = append(hit.signals, s)
		if s.at.After(hit.lastAt) {
			hit.lastAt = s.at
		}
	}
	fmt.Printf("== 1. 案件聚合（同主体 + 创建后 30 分钟内）==\n线索 %d 条 → 案件 %d 个\n", len(signals), len(cases))
	for _, c := range cases {
		fmt.Printf("C%d %s 线索=%d 首=%s 末=%s", c.id, c.subject, len(c.signals),
			c.openedAt.Format("15:04"), c.lastAt.Format("15:04"))
		if c.id == 4 {
			fmt.Printf("（距 C1 创建 %.0fm > 30m，另开新案）", c.signals[0].at.Sub(cases[0].openedAt).Minutes())
		}
		fmt.Println()
	}

	// 2. C1 的生命周期：认领要抢，处置要记动作，申诉要换人复核，成立才回滚。
	c := cases[0]
	const slaHours, appealSlaHours = 4, 24
	fmt.Println("\n== 2. C1 生命周期 ==")
	fmt.Printf("%s pending  opened（SLA 截止 %s）\n", c.openedAt.Format("15:04"),
		c.openedAt.Add(slaHours*time.Hour).Format("15:04"))
	if claim(c, "A") {
		fmt.Printf("%s claimed  assignee=%s；再次认领 by B → %v（已不是 pending）\n",
			at(10, 10).Format("15:04"), c.assignee, claim(c, "B"))
	}
	c.status, c.actions = "decided", 2
	decidedAt := at(10, 40)
	fmt.Printf("%s decided  reviewer=A actions=%d(active)\n", decidedAt.Format("15:04"), c.actions)
	appealAt, resolvedAt := at(11, 0), at(13, 30)
	c.status = "appealing"
	fmt.Printf("%s appealing ticket=T-1001；%s 复核 reviewer=B 结论=成立\n", appealAt.Format("15:04"), resolvedAt.Format("15:04"))
	c.status, c.actions = "closed", 0
	fmt.Printf("%s closed  rolled_back=2 剩余active=%d\n", resolvedAt.Format("15:04"), c.actions)

	// 3. SLA 与统计：用一个固定观察时刻 as_of，避免每次运行时间漂移。
	asOf := at(15, 0)
	workMins, appealMins := decidedAt.Sub(c.openedAt).Minutes(), resolvedAt.Sub(appealAt).Minutes()
	fmt.Printf("\n== 3. SLA 与统计（as_of=%s）==\n", asOf.Format("15:04"))
	fmt.Printf("C1 处理时长=%.0fm / SLA %dh → %s；申诉时长=%.0fm / SLA %dh → %s\n",
		workMins, slaHours, ok(workMins <= slaHours*60), appealMins, appealSlaHours, ok(appealMins <= appealSlaHours*60))
	backlog, overdue, closed := 0, 0, 0
	for _, cc := range cases {
		if cc.status == "closed" {
			closed++
			continue
		}
		backlog++
		if asOf.After(cc.openedAt.Add(slaHours * time.Hour)) {
			overdue++
		}
	}
	fmt.Printf("积压=%d 已结案=%d 超时=%d 超时率=%.1f%%\n", backlog, closed, overdue, 100*float64(overdue)/float64(backlog))
	fmt.Printf("申诉=1 成立=1 翻案率(已结案口径)=%.1f%% 翻案率(全部案件口径)=%.1f%%\n",
		100*1.0/float64(closed), 100*1.0/float64(len(cases)))
}

func claim(c *caseRec, who string) bool {
	if c.status != "pending" {
		return false
	}
	c.status, c.assignee = "claimed", who
	return true
}

func ok(v bool) string {
	if v {
		return "达标"
	}
	return "超时"
}
