package main

import "fmt"

type Order struct {
	Amount int64
	VIP    bool
}

type Decision struct {
	Action string
	Reason string
}

// Rule 是一行「规则即数据」：条件和动作都是函数值，顺序即优先级。
type Rule struct {
	Name  string
	Match func(Order) bool
	Apply func(Order) Decision
}

var rules = []Rule{
	{"金额非法", func(o Order) bool { return o.Amount < 0 },
		func(Order) Decision { return Decision{"reject", "金额小于 0"} }},
	{"VIP 满减", func(o Order) bool { return o.VIP && o.Amount >= 100 },
		func(Order) Decision { return Decision{"pay", "VIP 减 20"} }},
	{"普通满减", func(o Order) bool { return o.Amount >= 100 },
		func(Order) Decision { return Decision{"pay", "普通减 20"} }},
}

// Decide 是控制：按顺序找第一条命中的规则，命中就返回，不继续匹配。
func Decide(rules []Rule, o Order) Decision {
	for _, r := range rules {
		if r.Match(o) {
			return r.Apply(o)
		}
	}
	return Decision{"review", "没有规则命中，转人工"}
}

func runRules() {
	cases := []Order{
		{Amount: -1},
		{Amount: 150, VIP: true},
		{Amount: 150},
		{Amount: 30},
	}
	for _, o := range cases {
		d := Decide(rules, o)
		fmt.Printf("订单 %+v → %s（%s）\n", o, d.Action, d.Reason)
	}
}
