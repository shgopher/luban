// 49.1 账号生命周期状态机：转移表是唯一事实来源。
// 运行：go run state.go
package main

import (
	"fmt"
	"sort"
)

type State string

const (
	Pending  State = "pending"
	Active   State = "active"
	Locked   State = "locked"
	Disabled State = "disabled"
	Deleted  State = "deleted"
)

var all = []State{Pending, Active, Locked, Disabled, Deleted}

// 合法边。写在这里而不是散在 if 里：加状态只改这张表。
var edges = map[State][]State{
	Pending:  {Active, Deleted},           // 激活 / 超期未激活清理
	Active:   {Locked, Disabled, Deleted}, // 风控锁定 / 停用 / 注销
	Locked:   {Active, Disabled},          // 解锁 / 直接停用
	Disabled: {Active, Deleted},           // 复职 / 保留期满墓碑化
	Deleted:  {},                          // 终态
}

// 副作用挂在边上：状态变了但令牌没撤，等于没变。
var effects = map[[2]State][]string{
	{Pending, Active}:   {"绑定初始凭证", "加默认角色", "记录入职单号"},
	{Pending, Deleted}:  {"清空 PII", "保留 uid 墓碑"},
	{Locked, Active}:    {"清除风控标记", "记解锁审计"},
	{Active, Locked}:    {"踢掉全部会话", "记风控事件"},
	{Active, Disabled}:  {"吊销全部凭证", "撤销全部令牌", "踢会话", "通知 owner"},
	{Locked, Disabled}:  {"吊销全部凭证", "撤销全部令牌"},
	{Disabled, Active}:  {"要求重设凭证", "记录复职审批单号"},
	{Active, Deleted}:   {"吊销全部凭证", "撤销令牌", "清空 PII", "保留 uid 墓碑"},
	{Disabled, Deleted}: {"确认凭证已吊销", "清空 PII", "保留 uid 墓碑 + 审计"},
}

func can(from, to State) bool {
	for _, s := range edges[from] {
		if s == to {
			return true
		}
	}
	return false
}

func main() {
	n := 0
	for _, f := range all {
		n += len(edges[f])
	}
	fmt.Printf("状态数 %d，合法边 %d 条\n\n", len(all), n)

	fmt.Print("        ")
	for _, t := range all {
		fmt.Printf("%-9s", t)
	}
	fmt.Println()
	for _, f := range all {
		fmt.Printf("%-8s", f)
		for _, t := range all {
			if can(f, t) {
				fmt.Printf("%-9s", "✓")
			} else {
				fmt.Printf("%-9s", "·")
			}
		}
		fmt.Println()
	}

	fmt.Println("\nactive → disabled 副作用：", effects[[2]State{Active, Disabled}])
	fmt.Println("locked → deleted 合法吗：", can(Locked, Deleted))

	// 两条结构性检查：非终态必须有出口；每条边必须挂副作用。
	var deadEnds, noEffect []string
	for _, f := range all {
		if len(edges[f]) == 0 && f != Deleted { // Deleted 是终态，没出口是对的
			deadEnds = append(deadEnds, string(f))
		}
		for _, t := range edges[f] {
			if len(effects[[2]State{f, t}]) == 0 {
				noEffect = append(noEffect, string(f)+" → "+string(t))
			}
		}
	}
	sort.Strings(noEffect)
	fmt.Println("没有出口的非终态：", deadEnds)
	fmt.Println("没有挂副作用的边：", noEffect)
}
