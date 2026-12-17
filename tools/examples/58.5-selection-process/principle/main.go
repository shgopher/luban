package main

import "fmt"

type gate struct {
	key, name string
	days      int // 证据缺了，补齐它要几个工作日
}

var gates = []gate{
	{"problem", "问题定义", 1}, {"candidates", "候选长名单", 3}, {"veto", "否决项", 2},
	{"poc", "POC", 10}, {"security", "安全评审", 3}, {"legal", "法务与采购", 5},
	{"exit", "退出计划", 2}, {"adr", "决策记录", 1}, {"budget", "预算", 1},
}

type selection struct {
	name       string
	candidates int
	done       map[string]bool   // 其余 8 道门的证据；漏写就是 false
	waivers    map[string]string // 门 key → 书面豁免到期日（含当天）
	today      string
}

func (s selection) passed(k string) bool {
	return s.done[k] || (k == "candidates" && s.candidates >= 3)
}

func (s selection) waived(k string) bool {
	return s.waivers[k] >= s.today // 没写豁免是空串 ""，一定小于任何日期
}

func main() {
	all := map[string]bool{"problem": true, "veto": true, "poc": true, "security": true,
		"legal": true, "exit": true, "adr": true, "budget": true}
	good := selection{name: "消息队列选型", candidates: 4, done: all, today: "2026-12-17"}
	half := map[string]bool{"problem": true, "poc": true, "security": true, "adr": true, "budget": true}
	bad := selection{name: "缓存中间件选型", candidates: 1, done: half,
		waivers: map[string]string{"legal": "2027-01-31"}, today: "2026-12-17"}

	for _, s := range []selection{good, bad} {
		blocked, days := 0, 0
		fmt.Printf("== 选型门禁：%s（评估日 %s） ==\n", s.name, s.today)
		for _, g := range gates {
			status, note := "PASS ", ""
			if s.waived(g.key) {
				note = " ← 书面豁免至 " + s.waivers[g.key]
			} else if !s.passed(g.key) {
				status, blocked, days = "BLOCK", blocked+1, days+g.days
			}
			fmt.Printf("  %s %s（补 %d 天）%s\n", status, g.name, g.days, note)
		}
		if blocked == 0 {
			fmt.Println("  结论：9 道门全过，允许进决策会")
		} else {
			fmt.Printf("  结论：%d 道门未过，还差 %d 个工作日（约 %d 周），不能进决策会\n",
				blocked, days, (days+4)/5)
		}
		fmt.Println()
	}
}
