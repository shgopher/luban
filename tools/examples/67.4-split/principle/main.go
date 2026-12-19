// 分账、商户结算与提现 · 原理版：一笔 1000 元订单按规则拆给三方，余数按最大余数法补齐；结算 T+1；提现冻结与审核。
package main

import (
	"fmt"
	"sort"
)

type party struct {
	name string
	bps  int64 // 分账比例（基点）：100% = 10000，80% = 8000
}

// split 返回平台手续费和各方分账金额；比例合计超过 100% 时拒绝。
func split(total, feeBps int64, parties []party) (int64, map[string]int64, bool) {
	fee := (total*feeBps + 5000) / 10000 // 手续费四舍五入到分
	dist := total - fee
	var bps int64
	for _, p := range parties {
		bps += p.bps
	}
	if bps > 10000 {
		return fee, nil, false
	}
	alloc := map[string]int64{}
	type rem struct {
		name string
		frac int64
	}
	rems := make([]rem, 0, len(parties))
	var used int64
	for _, p := range parties {
		num := dist * p.bps
		alloc[p.name] = num / 10000
		used += num / 10000
		rems = append(rems, rem{p.name, num % 10000})
	}
	sort.SliceStable(rems, func(i, j int) bool {
		if rems[i].frac != rems[j].frac {
			return rems[i].frac > rems[j].frac
		}
		return rems[i].name < rems[j].name
	})
	for i := int64(0); i < dist-used; i++ { // 余下的几「分」按余数从大到小一家一分
		alloc[rems[i%int64(len(rems))].name]++
	}
	return fee, alloc, true
}

func main() {
	parties := []party{{"商户", 8000}, {"推广员", 1000}, {"供应商", 1000}}
	f1, a1, ok1 := split(100000, 200, parties)
	fmt.Printf("订单 O1 100000 分（手续费 2%%）：手续费=%d 分账合计=%d 商户=%d 推广员=%d 供应商=%d 可拆=%d 超100%%=%v\n",
		f1, a1["商户"]+a1["推广员"]+a1["供应商"], a1["商户"], a1["推广员"], a1["供应商"], 100000-f1, !ok1)
	f2, a2, _ := split(10001, 200, parties)
	fmt.Printf("订单 O2 10001 分（手续费 2%%）：手续费=%d 分账合计=%d 商户=%d 推广员=%d 供应商=%d 可拆=%d\n",
		f2, a2["商户"]+a2["推广员"]+a2["供应商"], a2["商户"], a2["推广员"], a2["供应商"], 10001-f2)
	_, _, okBad := split(100000, 200, []party{{"商户", 8000}, {"推广员", 2000}, {"供应商", 1000}})
	fmt.Printf("比例 80%%+20%%+10%%=110%% 拒绝=%v\n", !okBad)

	// 余额：available 可提现，pending 待结算，frozen 提现冻结
	bal := map[string]int64{"available": a1["商户"], "pending": a2["商户"], "frozen": 0}
	fmt.Printf("结算前：available=%d pending=%d（O1 已到 T+1，O2 未到）\n", bal["available"], bal["pending"])
	bal["available"] += bal["pending"] // T+1 日终结算 O2
	bal["pending"] = 0
	fmt.Printf("O2 结算后：available=%d pending=%d\n", bal["available"], bal["pending"])

	// 提现：单笔 >= 50000 分进入人工复核；其余自动打款
	withdraw := func(no, key string, amt int64) (string, int64) {
		if bal["available"] < amt {
			return "拒绝:余额不足", 0
		}
		bal["available"] -= amt
		bal["frozen"] += amt
		if amt >= 50000 {
			return "REVIEW", amt
		}
		bal["frozen"] -= amt
		return "PAID", amt
	}
	st, _ := withdraw("W1", "WD:O1", 50000)
	fmt.Printf("W1 提现 50000 → %s；available=%d frozen=%d\n", st, bal["available"], bal["frozen"])
	st, _ = withdraw("W2", "WD:O2", 40000)
	fmt.Printf("W2 提现 40000 → %s；available=%d frozen=%d\n", st, bal["available"], bal["frozen"])
	bal["frozen"] -= 50000 // 复核通过打款
	fmt.Printf("W1 复核通过：available=%d frozen=%d\n", bal["available"], bal["frozen"])
	st, _ = withdraw("W3", "WD:O3", 20000)
	fmt.Printf("W3 提现 20000 → %s；available=%d frozen=%d\n", st, bal["available"], bal["frozen"])
	fmt.Printf("全部成功分账合计=%d（O1 %d + O2 %d），提现成功=50000+20000=70000\n",
		a1["商户"]+a2["商户"], a1["商户"], a2["商户"])
}
