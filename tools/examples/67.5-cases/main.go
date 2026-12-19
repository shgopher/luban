// 67.5 原理版：名单 → 硬上限 → 矩阵 → 限额升档 → 复核超时兜底。
package main

import "fmt"

const hardCeiling = 200000 // 硬上限：任何限额与审批都不能越过

type Action int

func (a Action) String() string {
	return [...]string{"放行", "二次验证", "人工复核", "拦截"}[a]
}

// 行 = 金额档（<1千 / 1千–1万 / 1万–5万 / ≥5万），列 = 风险档（低 / 中 / 高 / 极高）。
var grid = [4][4]Action{
	{0, 0, 1, 3},
	{0, 1, 2, 3},
	{1, 2, 3, 3},
	{2, 3, 3, 3},
}

func band(amount int) int {
	switch {
	case amount < 1000:
		return 0
	case amount < 10000:
		return 1
	case amount < 50000:
		return 2
	default:
		return 3
	}
}

func decide(amount, risk, limit int, black bool) Action {
	if black { // 名单命中：确定性事实，先于一切
		return 3
	}
	if amount > hardCeiling { // 硬上限：不可协商
		return 3
	}
	a := grid[band(amount)][risk]
	if amount > limit && a < 2 { // 超限只升一档；复核 / 拦截不动
		a++
	}
	return a
}

func onTimeout(amount int) Action { // 复核超时：<1万放行补查，≥1万拒绝
	if amount >= 10000 {
		return 3
	}
	return 0
}

func main() {
	cases := []struct {
		amount, risk, limit int
		black               bool
	}{
		{500, 0, 5000, false},
		{6000, 0, 5000, false},
		{20000, 0, 10000, false},
		{300000, 0, 500000, false},
		{100, 0, 50000, true},
		{6000, 2, 50000, false},
	}
	for _, c := range cases {
		a := decide(c.amount, c.risk, c.limit, c.black)
		extra := ""
		if a == 2 { // 人工复核：再走一次超时兜底
			extra = fmt.Sprintf("；复核超时→%s", onTimeout(c.amount))
		}
		fmt.Printf("金额=%-7d 风险=%d 限额=%-7d 名单=%-5v → %s%s\n",
			c.amount, c.risk, c.limit, c.black, a, extra)
	}
}
