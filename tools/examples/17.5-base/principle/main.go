package main

import (
	"fmt"
	"math/rand"
)

// 柔性状态机：中间态 PAYING 对用户可见
const (
	created = "CREATED"
	paying  = "PAYING"
	paid    = "PAID"
	failed  = "FAILED"
)

type order struct {
	id    int
	state string
	tick  int64 // 进入当前状态的虚拟时间
}

var now int64

// 支付网关的权威结果：回调可能丢、可能重，但它自己是最准的
var authoritative = map[int]bool{}

// 回调必须幂等：只有第一次能从 PAYING/ CREATED 迁走，重复回调被吸收
func callback(o *order, success bool) bool {
	if o.state != paying && o.state != created {
		return false
	}
	if success {
		o.state = paid
	} else {
		o.state = failed
	}
	o.tick = now
	return true
}

func main() {
	rnd := rand.New(rand.NewSource(7)) // 固定种子，结果可复现
	const n = 10000
	orders := make([]*order, 0, n)
	dupAbsorbed, lostCallbacks, dupCallbacks := 0, 0, 0

	for i := 0; i < n; i++ {
		success := rnd.Float64() < 0.9
		authoritative[i] = success
		o := &order{id: i, state: created, tick: now}
		o.state = paying // 已发起支付，等待回调

		if rnd.Float64() > 0.03 { // 97% 的回调送达
			callback(o, success)
		} else {
			lostCallbacks++
		}
		if rnd.Float64() < 0.05 { // 5% 重复回调
			dupCallbacks++
			if !callback(o, success) {
				dupAbsorbed++
			}
		}
		orders = append(orders, o)
	}

	count := func() map[string]int {
		m := map[string]int{}
		for _, o := range orders {
			m[o.state]++
		}
		return m
	}

	before := count()
	fmt.Printf("回调处理完：PAID=%d FAILED=%d PAYING(悬挂)=%d（丢失 %d 次，重复 %d 次，被幂等吸收 %d 次）\n",
		before[paid], before[failed], before[paying], lostCallbacks, dupCallbacks, dupAbsorbed)

	// 对账/补偿：PAYING 超过 50ms 的，向网关查询权威结果
	const timeout = 50
	now = 60
	recovered, compensated := 0, 0
	for _, o := range orders {
		if o.state != paying || now-o.tick < timeout {
			continue
		}
		if authoritative[o.id] {
			o.state = paid
			recovered++
		} else {
			o.state = failed
			compensated++
		}
		o.tick = now
	}

	after := count()
	mismatch := 0
	for _, o := range orders {
		if (o.state == paid) != authoritative[o.id] {
			mismatch++
		}
	}
	fmt.Printf("补偿后：PAID=%d FAILED=%d PAYING=%d（查询补回 %d 单，确认失败 %d 单）\n",
		after[paid], after[failed], after[paying], recovered, compensated)
	fmt.Printf("与网关权威结果比对：不一致 %d 单（漏单率 %.4f%%）\n", mismatch, 100*float64(mismatch)/n)
}
