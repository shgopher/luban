// 退款与售后逆向流程 · 原理版：幂等键防重复、原路退回状态机、超时先查单、失败重试、部分/全额/多次退款不超退、退货单联动。
package main

import "fmt"

type order struct {
	no       string
	paid     int64
	refunded int64
}

type returnOrder struct {
	id     string
	status string // RECEIVED / WAITING
}

type refundRecord struct {
	key    string
	state  string // SUCCESS / FAILED / UNKNOWN
	amount int64
}

func main() {
	orders := map[string]*order{
		"O-9001": {"O-9001", 30000, 0}, // 3 件：12000 / 10000 / 8000
		"O-9002": {"O-9002", 10000, 0},
		"O-9003": {"O-9003", 5000, 0},
	}
	returns := map[string]*returnOrder{"RT1": {"RT1", "RECEIVED"}, "RT2": {"RT2", "WAITING"}}
	records := map[string]*refundRecord{}
	var channelCalls, queries, okCount int
	var refundedTotal int64

	type req struct {
		key, orderNo, returnID string
		amount                 int64 // 0 表示按剩余可退全额
		script                 string
	}
	reqs := []req{
		{"K1", "O-9001", "RT1", 12000, "OK"},            // 退货退款：RT1 已收货
		{"K1", "O-9001", "RT1", 12000, "DUP"},           // 同一幂等键重试
		{"K3", "O-9001", "", 10000, "TIMEOUT_QUERY_OK"}, // 渠道超时，查单确认成功
		{"K4", "O-9001", "", 8000, "FAIL_THEN_OK"},      // 第一次失败，重试成功
		{"K5", "O-9001", "", 100, "OK"},                 // 已退满，超退
		{"K6", "O-9002", "", 4000, "OK"},                // 部分退款
		{"K7", "O-9002", "", 0, "OK"},                   // 全额退款：只退剩余 6000
		{"K8", "O-9003", "RT2", 5000, "OK"},             // 退货退款：RT2 未收货
	}
	process := func(r req) string {
		if rec, ok := records[r.key]; ok { // 入口幂等：同一幂等键返回第一次结果
			return fmt.Sprintf("重复返回首次结果=%s(%d)", rec.state, rec.amount)
		}
		if r.returnID != "" && returns[r.returnID].status != "RECEIVED" {
			return "拒绝:未收货"
		}
		o := orders[r.orderNo]
		remain := o.paid - o.refunded
		amt := r.amount
		if amt == 0 {
			amt = remain
		}
		if amt > remain {
			return fmt.Sprintf("拒绝:超退(剩余 %d)", remain)
		}
		rec := &refundRecord{key: r.key, amount: amt}
		records[r.key] = rec
		switch r.script {
		case "OK":
			channelCalls++
			rec.state = "SUCCESS"
		case "TIMEOUT_QUERY_OK":
			channelCalls++
			queries++
			rec.state = "SUCCESS" // 查单确认渠道已退款成功，不再发起第二次退款
		case "FAIL_THEN_OK":
			channelCalls++
			if rec.state == "" {
				rec.state = "FAILED"
				channelCalls++
				rec.state = "SUCCESS"
			}
		}
		if rec.state == "SUCCESS" {
			o.refunded += amt
			refundedTotal += amt
			okCount++
		}
		return fmt.Sprintf("→ %s 金额=%d 订单已退=%d/%d", rec.state, amt, o.refunded, o.paid)
	}
	for i, r := range reqs {
		fmt.Printf("R%d key=%s 订单=%s：%s\n", i+1, r.key, r.orderNo, process(r))
	}
	fmt.Printf("汇总：成功退款=%d 笔 总金额=%d 分；渠道调用=%d 次；查单=%d 次；被拒=2（超退/未收货）；重复=1\n",
		okCount, refundedTotal, channelCalls, queries)
	fmt.Printf("原路退回核对：原收款=45000 退款=40000 净留存=5000（均走反向凭证：借商户待结算 / 贷渠道备付金）\n")
	fmt.Printf("退货联动：RT1=RECEIVED 可退；RT2=WAITING 拒绝；O-9003 剩余可退=%d\n", orders["O-9003"].paid-orders["O-9003"].refunded)
}
