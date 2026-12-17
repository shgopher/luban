package main

import "fmt"

func price(amount int, vip bool, min int, inclusive bool) int {
	if amount > min || (inclusive && amount == min) {
		amount -= 2000
	}
	if vip {
		amount = amount * 90 / 100
	}
	return amount
}

var snaps = [][3]int{{5000, 0, 5000}, {10000, 0, 8000}, {10000, 1, 7200}, {15000, 1, 11700}, {9999, 1, 8999}, {0, 0, 0}}

func check(name string, fn func(int, bool) int) int {
	ok := 0
	for _, s := range snaps {
		if got := fn(s[0], s[1] == 1); got == s[2] {
			ok++
		} else {
			fmt.Printf("  漂移: %d,vip=%d 快照=%d 现在=%d\n", s[0], s[1], s[2], got)
		}
	}
	fmt.Printf("%s: %d/%d 一致\n", name, ok, len(snaps))
	return ok
}

func main() {
	check("织网：冻结旧行为", func(a int, v bool) int { return price(a, v, 10000, true) })
	withCoupon := func(a int, v bool, c int) int { return price(max(a-c, 0), v, 10000, true) } // 长芽：新逻辑长在外面
	check("长芽（coupon=0）", func(a int, v bool) int { return withCoupon(a, v, 0) })
	fmt.Printf("新芽新行为: 12000,true,1000 -> %d\n", withCoupon(12000, true, 1000))
	if check("动刀（>= 改成 >）", func(a int, v bool) int { return price(a, v, 10000, false) }) != len(snaps) {
		fmt.Println("棘轮门禁: 快照不过，拒绝合入")
		return
	}
	fmt.Println("棘轮门禁: 通过")
}
