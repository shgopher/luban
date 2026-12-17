package selection

import rego.v1

# 九道门，和原理版的 gates 一一对应：key 对应 input.done 里的证据，days 是补齐要的工作日。
gates := [
	{"key": "problem", "name": "问题定义", "days": 1},
	{"key": "candidates", "name": "候选长名单", "days": 3},
	{"key": "veto", "name": "否决项", "days": 2},
	{"key": "poc", "name": "POC", "days": 10},
	{"key": "security", "name": "安全评审", "days": 3},
	{"key": "legal", "name": "法务与采购", "days": 5},
	{"key": "exit", "name": "退出计划", "days": 2},
	{"key": "adr", "name": "决策记录", "days": 1},
	{"key": "budget", "name": "预算", "days": 1},
]

default allow := false

# ev：把长名单的候选数换算成一道门的证据；input 里漏写的字段按 false 处理，不会静默通过。
ev := object.union(
	object.get(input, "done", {}),
	{"candidates": object.get(input, "candidates", 0) >= 3},
)

passed(g) if {
	ev[g.key] == true
}

# waived：有书面豁免，而且到期日不早于评估日（日期是 YYYY-MM-DD，按字符串比大小即可）。
waived(g) if {
	until := object.get(object.get(input, "waivers", {}), g.key, "")
	until >= object.get(input, "today", "9999-12-31")
}

blocked := [g | some g in gates; not waived(g); not passed(g)]

missing_days := sum([g.days | some g in blocked])

weeks := ceil(missing_days / 5)

allow if {
	count(blocked) == 0
}

status(g) := "PASS " if {
	waived(g)
} else := "PASS " if {
	passed(g)
} else := "BLOCK"

note(g) := sprintf(" ← 书面豁免至 %s", [input.waivers[g.key]]) if {
	waived(g)
} else := ""

verdict := "9 道门全过，允许进决策会" if {
	count(blocked) == 0
} else := sprintf("%d 道门未过，还差 %d 个工作日（约 %d 周），不能进决策会", [count(blocked), missing_days, weeks])

lines := [sprintf("  %s %s（补 %d 天）%s", [status(g), g.name, g.days, note(g)]) | some g in gates]

report := sprintf("== 选型门禁：%s（评估日 %s） ==\n%s\n  结论：%s", [
	object.get(input, "name", "(未命名选型)"),
	object.get(input, "today", ""),
	concat("\n", lines),
	verdict,
])

decision := {
	"name": object.get(input, "name", "(未命名选型)"),
	"today": object.get(input, "today", ""),
	"allow": allow,
	"blocked": [g.name | some g in blocked],
	"missing_days": missing_days,
	"weeks": weeks,
	"gates": [{"status": status(g), "name": g.name, "days": g.days} | some g in gates],
}