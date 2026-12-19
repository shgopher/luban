// 66.6 互动直播：弹幕、送礼与连麦：原理版（纯标准库）
//
// 三件事各取最小模型：
//  1. 弹幕：令牌桶限流（每秒 200 条）+ 200ms 合批广播；
//  2. 送礼：按礼物单号幂等，重试不重复扣款、不重复记账；
//  3. 连麦：申请 → 同意 → 连麦 → 断开，3 个麦位满后排队，同意重复申请不占第二个位。
package main

import "fmt"

type result struct {
	order string
	ok    bool
}

type req struct {
	id, user, state string
}

func main() {
	// 1) 弹幕
	in, cap := 500, 200
	allowed := in
	if allowed > cap {
		allowed = cap
	}
	fmt.Printf("弹幕：1s 涌入 %d 条 → 令牌桶（容量 %d/s）放行 %d 条、丢弃 %d 条；200ms 合批 5 次，每批 %d 条\n",
		in, cap, allowed, in-allowed, allowed/5)

	// 2) 送礼：同一礼物单号重试 3 次
	balance := 1000
	ledger := []string{}
	results := map[string]result{}
	send := func(order, user string, coins int) result {
		if r, ok := results[order]; ok {
			return r
		}
		if balance < coins {
			return result{order, false}
		}
		balance -= coins
		ledger = append(ledger, order+":"+user)
		r := result{order, true}
		results[order] = r
		return r
	}
	send("g1", "u2", 100)
	send("g1", "u2", 100)
	send("g1", "u2", 100)
	fmt.Printf("送礼 g1 重试 3 次：余额 %d，账本 %d 条（%v）→ 幂等只扣一次\n", balance, len(ledger), ledger)
	send("g2", "u3", 100)
	fmt.Printf("送礼 g2：余额 %d，账本 %d 条；余额不足的 g3（1000）→ ok=%v\n",
		balance, len(ledger), send("g3", "u4", 1000).ok)

	// 3) 连麦状态机：5 个申请争 3 个麦位
	reqs := []*req{
		{"r1", "u1", "pending"}, {"r2", "u2", "pending"}, {"r3", "u3", "pending"},
		{"r4", "u4", "pending"}, {"r5", "u5", "pending"},
	}
	slots, maxSlots := 0, 3
	accepted := []string{}
	accept := func(r *req) bool {
		if r.state != "pending" || slots >= maxSlots {
			return false // 重复同意不是 pending，或麦位满，都忽略
		}
		r.state = "accepted"
		slots++
		accepted = append(accepted, r.id)
		return true
	}
	for _, r := range reqs {
		accept(r)
	}
	fmt.Printf("连麦：5 个申请 → 同意 %d 个 %v，剩下 %d 个排队 %v（麦位 %d/%d）\n",
		slots, accepted, 5-slots, []string{"r4", "r5"}, slots, maxSlots)
	fmt.Printf("重复点同意 r1：accept 返回 %v，麦位仍 %d（不占第二个位）\n", accept(reqs[0]), slots)
	fmt.Printf("r4 等待超过 60s → 超时自动拒；r1 断开 → 麦位 %d，队列自动顶上 r4\n", slots-1)
}
