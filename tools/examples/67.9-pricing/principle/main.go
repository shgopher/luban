// 计价、优惠与分摊 · 原理版：满减/折扣互斥选优、券门槛校验、会员折扣、按原价比例分摊优惠（最大余数法）、退款按分摊实付退。
package main

import (
	"fmt"
	"sort"
)

func allocate(total int64, weights []int64) []int64 {
	var sum int64
	for _, w := range weights {
		sum += w
	}
	out := make([]int64, len(weights))
	type rem struct {
		i    int
		frac int64
	}
	rems := make([]rem, len(weights))
	var used int64
	for i, w := range weights {
		num := total * w
		out[i] = num / sum
		used += out[i]
		rems[i] = rem{i, num % sum}
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].frac > rems[b].frac })
	for k := int64(0); k < total-used; k++ {
		out[rems[k].i]++
	}
	return out
}

func main() {
	// 方案 A：3 件商品，小计 18000 分；满减组 P1(满 150 减 30) 与 D2(全场 9 折) 互斥，选优惠大的
	prices := []int64{10000, 5000, 3000}
	skus := []string{"A", "B", "C"}
	var subtotal int64
	for _, p := range prices {
		subtotal += p
	}
	var chosen int64
	note := ""
	if subtotal >= 15000 {
		p1 := int64(3000)
		d2 := subtotal * 10 / 100
		if p1 >= d2 {
			chosen, note = p1, fmt.Sprintf("选 P1(%d)，D2(%d) 互斥被拒", p1, d2)
		} else {
			chosen, note = d2, fmt.Sprintf("选 D2(%d)，P1(%d) 互斥被拒", d2, p1)
		}
	}
	var coupon int64
	couponNote := "未达门槛(15000)"
	if subtotal >= 15000 {
		coupon, couponNote = 2000, "可用"
	}
	after := subtotal - chosen - coupon
	memberOff := after - (after*95+50)/100 // 会员 95 折：四舍五入到分
	final := after - memberOff
	discount := chosen + coupon + memberOff
	fmt.Printf("方案A 小计=%d 满减组：%s；店铺券C1 %s=%d；会员95折 基数=%d 优惠=%d 折后=%d\n",
		subtotal, note, couponNote, coupon, after, memberOff, final)
	fmt.Printf("方案A 优惠合计=%d 实付=%d\n", discount, final)
	alloc := allocate(discount, prices)
	var check int64
	for i := range skus {
		check += alloc[i]
		fmt.Printf("  分摊 %s：原价=%d 优惠=%d 实付=%d\n", skus[i], prices[i], alloc[i], prices[i]-alloc[i])
	}
	fmt.Printf("分摊合计=%d（应等于优惠合计 %d，差=%d）\n", check, discount, check-discount)

	// 方案 B：小计 10000，满减与店铺券都未达门槛，只用 9 折券 + 会员 95 折
	sub2 := int64(10000)
	d2 := sub2 * 10 / 100
	after2 := sub2 - d2
	mem2 := after2 - (after2*95+50)/100
	fmt.Printf("方案B 小计=%d：P1=%s C1=%s D2(9折)=%d 会员95折=%d 实付=%d\n",
		sub2, "拒绝(未达15000)", "拒绝(未达15000)", d2, mem2, after2-mem2)

	// 方案 A 退款：按商品分摊后的实付退，不退券；整单全退时店铺券退回、平台满减名额不恢复
	paid := []int64{prices[0] - alloc[0], prices[1] - alloc[1], prices[2] - alloc[2]}
	var refunded int64
	for i, idx := range []int{1, 0, 2} {
		refunded += paid[idx]
		fmt.Printf("退款第 %d 笔：退 %s → %d 分；累计已退=%d\n", i+1, skus[idx], paid[idx], refunded)
	}
	fmt.Printf("整单全退：累计退=%d（应等于实付 %d）；C1 券=RETURNED；P1 满减名额不恢复；再退 100 超上限=%v\n",
		refunded, final, refunded+100 > final)
}
