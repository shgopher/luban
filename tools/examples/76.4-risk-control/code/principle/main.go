package main

import "fmt"

type Limit struct{ Single, Day int64 } // 限额单位：元

type Txn struct {
	ID, Cust, Card string
	Hour           int
	Amt            int64
	NewPayee       bool
}

var gray = map[string]bool{"C002": true, "C003": true} // 灰名单：有疑点，不直接拒
var white = map[string]bool{"C003": true}              // 白名单：只免“名单类”拦截

// decide 按“便宜且硬”的顺序判定：名单 → 限额 → 行为规则；命中的原因码全部留下
func decide(t Txn, lim Limit, used int64) (string, []string) {
	var deny, review []string
	if t.Card == "6222****9999" {
		deny = append(deny, "R01 黑名单-卡号")
	}
	if t.Amt > lim.Single {
		deny = append(deny, "R02 超单笔限额")
	}
	if used+t.Amt > lim.Day {
		deny = append(deny, "R03 超日累计限额")
	}
	if !white[t.Cust] && gray[t.Cust] && t.Amt > 10000 {
		review = append(review, "R11 灰名单+大额")
	}
	if t.Hour < 6 && t.Amt > 10000 {
		review = append(review, "R12 深夜大额")
	}
	if t.NewPayee && t.Amt > 30000 {
		review = append(review, "R13 新对手方大额")
	}
	if len(deny) > 0 {
		return "拒绝", deny
	}
	if len(review) > 0 {
		return "复核", review
	}
	return "通过", []string{"R99 无命中"}
}

func main() {
	limits := map[string]Limit{"C001": {50000, 200000}, "C002": {20000, 50000}, "C003": {100000, 500000}}
	used := map[string]int64{} // 当日已占用；只有“通过”才占用
	txns := []Txn{
		{"F01", "C001", "6222****0001", 14, 8000, false},
		{"F02", "C001", "6222****0001", 14, 60000, false},
		{"F03", "C001", "6222****0001", 14, 45000, false},
		{"F04", "C001", "6222****0001", 14, 155000, true},
		{"F05", "C002", "6222****0002", 14, 18000, false},
		{"F07", "C003", "6222****0003", 2, 80000, true},
		{"F09", "C001", "6222****9999", 14, 100, false},
	}
	for _, t := range txns {
		dec, codes := decide(t, limits[t.Cust], used[t.Cust])
		if dec == "通过" {
			used[t.Cust] += t.Amt
		}
		fmt.Printf("%s %s 金额=%6d 决策=%-2s 原因码=%v 当日累计=%d\n",
			t.ID, t.Cust, t.Amt, dec, codes, used[t.Cust])
	}
}