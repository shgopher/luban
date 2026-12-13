// 原理版：给定 20 次提交，算出上下文两两共变率。
// 跑法：go run main.go
// 输入是一行一次提交，路径第一段是上下文名；同名上下文在一次提交里只算一次。
package main

import (
	"fmt"
	"sort"
	"strings"
)

var commits = []string{
	"trade/order.go trade/order_test.go pricing/price.go",
	"trade/order.go pricing/price.go",
	"trade/cancel.go pricing/refund_rule.go",
	"pricing/price.go pricing/coupon.go",
	"trade/order.go trade/cancel.go pricing/price.go",
	"inventory/stock.go trade/order.go",
	"inventory/stock.go inventory/lock.go",
	"fulfillment/ship.go fulfillment/ship_test.go",
	"fulfillment/ship.go notification/sms.go",
	"trade/order.go fulfillment/ship.go",
	"pricing/price.go pricing/coupon_test.go",
	"inventory/stock.go fulfillment/ship.go",
	"notification/sms.go notification/template.go",
	"trade/order.go pricing/price.go inventory/stock.go",
	"catalog/product.go catalog/product_test.go",
	"catalog/product.go pricing/price.go",
	"trade/cancel.go pricing/refund_rule.go fulfillment/ship.go",
	"fulfillment/ship.go trade/order_test.go",
	"notification/sms.go trade/order.go",
	"inventory/lock.go inventory/stock.go trade/order.go",
}

func contextSet(line string) map[string]bool {
	set := map[string]bool{}
	for _, f := range strings.Fields(line) {
		ctx, _, ok := strings.Cut(f, "/")
		if ok {
			set[ctx] = true
		}
	}
	return set
}

type result struct {
	a, b string
	both int
	rate float64
}

func main() {
	sets := make([]map[string]bool, 0, len(commits))
	total := map[string]int{}
	for _, row := range commits {
		s := contextSet(row)
		sets = append(sets, s)
		for c := range s {
			total[c]++
		}
	}

	names := make([]string, 0, len(total))
	for c := range total {
		names = append(names, c)
	}
	sort.Strings(names)

	fmt.Printf("=== 各上下文被改动的提交数（共 %d 次提交）===\n", len(commits))
	for _, c := range names {
		fmt.Printf("%-14s %2d 次\n", c, total[c])
	}

	var rs []result
	for i, a := range names {
		for _, b := range names[i+1:] {
			both := 0
			for _, s := range sets {
				if s[a] && s[b] {
					both++
				}
			}
			if both == 0 {
				continue
			}
			m := total[a]
			if total[b] < m {
				m = total[b]
			}
			rs = append(rs, result{a, b, both, float64(both) / float64(m)})
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].rate > rs[j].rate })

	fmt.Println("\n=== 两两共变率 = 同时改的次数 / min(各自次数) ===")
	for _, r := range rs {
		flag := ""
		if r.rate >= 0.6 {
			flag = "  ← 边界可疑：合并，或加防腐层"
		}
		fmt.Printf("%-12s × %-12s 共同改 %2d 次，共变率 %.2f%s\n", r.a, r.b, r.both, r.rate, flag)
	}
}
