package main

// Rule 是最轻的策略：一个函数值。
type Rule func(cents int) int

var rules = map[string]Rule{
	"vip":    func(c int) int { return c * 90 / 100 },
	"coupon": func(c int) int { return c * 80 / 100 },
}

func price(kind string, cents int) int {
	if r, ok := rules[kind]; ok {
		return r(cents)
	}
	return cents
}
