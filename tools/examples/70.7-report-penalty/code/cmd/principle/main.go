// 原理版：举报去重与聚合升优先 → 审核受理 → 账号处罚 + 信用台账 → 申诉回滚。
// 只用 Go 标准库，go run ./cmd/principle 直接跑。
package main

import (
	"fmt"
	"sort"
)

type report struct {
	reporter int
	target   string
	reason   string
}

type penalty struct {
	id     int
	user   string
	kind   string // 禁言 / 封禁 / 限流
	delta  int    // 对信用分的影响
	status string // active / revoked
}

type ledger struct {
	user  string
	delta int
	note  string
}

func main() {
	// 1. 三条举报：同一人重复提交 5 次，另两人各 1 次
	raw := []report{
		{101, "u2001", "诈骗"}, {101, "u2001", "诈骗"}, {101, "u2001", "诈骗"},
		{101, "u2001", "诈骗"}, {101, "u2001", "诈骗"},
		{102, "u2001", "诈骗"}, {103, "u2001", "诈骗"},
	}
	seen := map[string]bool{}
	ticket := map[string]int{}
	for _, r := range raw {
		key := fmt.Sprintf("%d|%s|%s", r.reporter, r.target, r.reason)
		if seen[key] {
			continue // 同一举报人去重：重复提交不计数
		}
		seen[key] = true
		ticket[r.target+"|"+r.reason]++
	}
	priority := map[string]string{}
	for k, n := range ticket {
		priority[k] = "普通"
		if n >= 3 { // 3 个不同举报人 → 升级为紧急工单
			priority[k] = "紧急"
		}
		fmt.Printf("工单 %s 独立举报人=%d 优先级=%s\n", k, n, priority[k])
	}

	// 2. 审核受理：处罚 + 写信用台账（score = 100 + 所有台账求和）
	ledgers := []ledger{}
	penalties := []penalty{}
	apply := func(p penalty, note string) {
		p.status = "active"
		penalties = append(penalties, p)
		ledgers = append(ledgers, ledger{p.user, p.delta, note})
	}
	score := func(user string) int {
		s := 100
		for _, l := range ledgers {
			if l.user == user {
				s += l.delta
			}
		}
		return s
	}
	apply(penalty{id: 1, user: "u2001", kind: "禁言", delta: -10}, "penalty:1")
	fmt.Printf("受理处罚 #1：u2001 禁言 24h，信用分=%d\n", score("u2001"))

	// 3. 申诉通过：处罚撤销 + 反向台账 +10（同一处罚只允许回滚一次）
	revoked := map[int]bool{}
	if !revoked[1] {
		revoked[1] = true
		penalties[0].status = "revoked"
		ledgers = append(ledgers, ledger{"u2001", 10, "revoke:1"})
	}
	// 重复点击申诉通过：已被撤销的不再加分
	if !revoked[1] {
		ledgers = append(ledgers, ledger{"u2001", 10, "revoke:1"})
	}
	fmt.Printf("申诉通过：处罚 #1 状态=%s，信用分=%d，台账=%v\n", penalties[0].status, score("u2001"), ledgers)

	// 4. 再犯封禁 -30，看信用分水位：>=90 正常，60-89 限流，<60 封禁
	apply(penalty{id: 2, user: "u2001", kind: "封禁", delta: -30}, "penalty:2")
	s := score("u2001")
	level := "正常"
	if s < 60 {
		level = "封禁"
	} else if s < 90 {
		level = "限流"
	}
	fmt.Printf("再犯封禁：信用分=%d 水位=%s\n", s, level)

	var notes []string
	for _, l := range ledgers {
		notes = append(notes, fmt.Sprintf("%s:%+d", l.note, l.delta))
	}
	sort.Strings(notes)
	fmt.Printf("最终台账：%v\n", notes)
}