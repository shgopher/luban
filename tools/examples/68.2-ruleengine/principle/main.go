// 最小规则引擎：规则是数据，按优先级排序，命中即短路，并留下命中记录。
package main

import (
	"fmt"
	"sort"
)

type request struct {
	amount    int
	newDevice bool
	black     bool
}

type rule struct {
	id       string
	name     string
	priority int
	action   string
	match    func(request) bool
}

func main() {
	// 故意不按优先级定义：优先级是数据的一部分，不靠代码书写顺序。
	rules := []rule{
		{"R3", "单笔超限", 30, "reject", func(r request) bool { return r.amount > 50000 }},
		{"R1", "黑名单", 10, "reject", func(r request) bool { return r.black }},
		{"R4", "新设备大额", 40, "verify", func(r request) bool { return r.newDevice && r.amount > 10000 }},
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].priority < rules[j].priority })

	req := request{amount: 60000, newDevice: true} // 黑名单为 false
	for _, ru := range rules {
		fmt.Printf("检查 %s %s（优先级 %d）\n", ru.id, ru.name, ru.priority)
		if ru.match(req) {
			fmt.Printf("命中 %s %s（优先级 %d）→ %s，短路\n", ru.id, ru.name, ru.priority, ru.action)
			return // 高优先级命中即返回，后面的 R4 不再评估
		}
	}
	fmt.Println("全部未命中 → pass")
}
