package main

import (
	"fmt"
	"regexp"
)

// 表 → 所属模块。真实项目里从目录或 schema 清单生成，这里写死三行便于手算。
var owner = map[string]string{
	"orders":  "订单",
	"users":   "用户",
	"coupons": "营销",
}

var joinRE = regexp.MustCompile(`(?i)\bjoin\s+(?:[a-z_][a-z0-9_]*\.)?([a-z_][a-z0-9_]*)`)

func main() {
	sqls := []string{
		"SELECT o.id, u.name FROM orders o JOIN users u ON u.id = o.buyer_id",
		"SELECT o.id, c.name FROM orders o JOIN coupons c ON c.id = o.coupon_id",
		"SELECT id, buyer_name FROM orders WHERE id = 1001",
	}
	for i, q := range sqls {
		m := joinRE.FindStringSubmatch(q)
		if m == nil {
			fmt.Printf("SQL%d: 无 JOIN，可独立执行\n", i+1)
			continue
		}
		right := m[1]
		if owner["orders"] != owner[right] {
			fmt.Printf("SQL%d: orders JOIN %s → 跨模块（%s × %s）\n", i+1, right, owner["orders"], owner[right])
		}
	}

	// 快照读：订单表冗余 buyer_name，不再读用户表。
	orders := map[int64]string{1001: "林小满"}
	fmt.Printf("快照读: id=1001 buyer_name=%s\n", orders[1001])
}
