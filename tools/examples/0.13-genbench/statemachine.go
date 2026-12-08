package main

import "fmt"

// move 是迁移表的一行：在 from 状态、遇到 event，能去 to。
type move struct{ from, event, to string }

var orderFlow = []move{
	{"待支付", "支付成功", "已支付"},
	{"已支付", "发货", "已发货"},
	{"已发货", "签收", "已完成"},
}

// Move 是控制：只认表，不认业务。表里没有这条迁移，就拒绝，而不是猜一个状态。
func Move(from, event string) (string, bool) {
	for _, m := range orderFlow {
		if m.from == from && m.event == event {
			return m.to, true
		}
	}
	return from, false
}

func runStateMachine() {
	cases := [][2]string{
		{"待支付", "支付成功"},
		{"已支付", "发货"},
		{"已支付", "签收"}, // 表里没有：已支付不能直接签收
	}
	for _, q := range cases {
		to, ok := Move(q[0], q[1])
		fmt.Printf("%s --%s--> %s（合法 = %v）\n", q[0], q[1], to, ok)
	}
}
