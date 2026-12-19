package main

import (
	"fmt"
	"sort"
)

// 76.2 增补示例：渠道路由结果如何进入 T 日清算（演示口径，金额单位是分）
// 渠道选择：状态可用 + 单笔金额不超上限 → 选手续费率最低的；并列选编号小的。

type channel struct {
	id      string
	feeBps  int64 // 手续费率，基点：20 = 0.20%
	capCent int64 // 单笔上限（分）
	up      bool
}

type order struct {
	no       string
	amount   int64  // 分
	expected string // 订单金额（分）
}

type routed struct {
	orderNo, channel string
	amount, feeCent  int64
}

func feeOf(amount int64, bps int64) int64 {
	// 四舍五入到分：amount × bps / 10000
	return (amount*bps + 5000) / 10000
}

func main() {
	chans := []channel{
		{"CH-A", 20, 5_000_000, true},   // 0.20%，单笔上限 50000.00
		{"CH-B", 15, 2_000_000, true},   // 0.15%，单笔上限 20000.00
		{"CH-C", 10, 10_000_000, false}, // 0.10%，单笔上限 100000.00，维护中
	}
	orders := []order{
		{"P-001", 800_000, "8000.00"},
		{"P-002", 3_000_000, "30000.00"},
		{"P-003", 4_500_000, "45000.00"},
		{"P-004", 500_000, "5000.00"},
		{"P-005", 12_000_000, "120000.00"},
	}

	fmt.Println("== 1) 渠道路由 ==")
	for _, c := range chans {
		state := "可用"
		if !c.up {
			state = "维护中"
		}
		fmt.Printf("  渠道 %s 费率 %.2f%% 单笔上限 %d.%02d %s\n", c.id, float64(c.feeBps)/100, c.capCent/100, c.capCent%100, state)
	}
	var rows []routed
	byNo := map[string]routed{}
	for _, o := range orders {
		var best *channel
		for i := range chans {
			c := &chans[i]
			if !c.up || o.amount > c.capCent {
				continue
			}
			if best == nil || c.feeBps < best.feeBps || (c.feeBps == best.feeBps && c.id < best.id) {
				best = c
			}
		}
		if best == nil {
			fmt.Printf("  %s 金额 %s → 拒绝：NEED_SPLIT，没有可用渠道能承接（超单笔上限或维护中）\n", o.no, o.expected)
			continue
		}
		fee := feeOf(o.amount, best.feeBps)
		r := routed{o.no, best.id, o.amount, fee}
		rows = append(rows, r)
		byNo[o.no] = r
		fmt.Printf("  %s 金额 %s → 渠道 %s 手续费 %d.%02d\n", o.no, o.expected, r.channel, fee/100, fee%100)
	}

	fmt.Println("== 2) 渠道超时重试：同一商户订单号幂等，不重复进清算 ==")
	retry := byNo["P-001"]
	fmt.Printf("  重放 P-001 → 返回原路由结果（渠道 %s，手续费 %d.%02d），清算行数不增加\n", retry.channel, retry.feeCent/100, retry.feeCent%100)

	fmt.Println("== 3) 分渠道清算汇总：以渠道对账单手续费为准，差异挂起 ==")
	// 渠道对账单回传的手续费（真实场景来自渠道清算文件）
	statementFee := map[string]int64{"CH-A": 14_910, "CH-B": 1_950}
	groups := map[string][]routed{}
	for _, r := range rows {
		groups[r.channel] = append(groups[r.channel], r)
	}
	var ids []string
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var sumAmt, sumFee int64
		for _, r := range groups[id] {
			sumAmt += r.amount
			sumFee += r.feeCent
		}
		state := "可入账"
		diff := statementFee[id] - sumFee
		if diff != 0 {
			state = "差异挂起（不自动改账）"
		}
		sign := ""
		if diff < 0 {
			sign = "-"
		}
		fmt.Printf("  渠道 %s：%d 笔，金额 %d.%02d，平台重算手续费 %d.%02d，渠道对账单 %d.%02d，差异 %s%d.%02d → %s\n",
			id, len(groups[id]), sumAmt/100, sumAmt%100, sumFee/100, sumFee%100,
			statementFee[id]/100, statementFee[id]%100, sign, abs(diff)/100, abs(diff)%100, state)
	}
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
