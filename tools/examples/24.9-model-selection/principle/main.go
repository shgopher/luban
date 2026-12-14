package main

import "fmt"

// Requirement 是选型前必须先问清的约束，字段顺序就是决策顺序。
type Requirement struct {
	CrossService  bool // 是否跨服务 / 跨库
	ThirdParty    bool // 是否包含不可改造的第三方
	OnlyNotify    bool // 是否只是「本地写 + 通知下游」
	NeedIsolation bool // 中间态是否不能被并发请求读到
	XAReady       bool // 参与方是否都支持 XA，且事务短、并发低
	Steps         int  // 业务步骤数
	Compensable   bool // 每一步是否都有语义逆操作
}

// choose 返回该约束组合下成本最低的可行方案。
func choose(r Requirement) string {
	switch {
	case !r.CrossService:
		return "本地事务"
	case r.ThirdParty && r.OnlyNotify:
		return "最大努力通知 + 对账"
	case r.ThirdParty:
		return "Saga（第三方步骤排最后）"
	case r.OnlyNotify:
		return "本地消息表 / 事务消息"
	case r.XAReady && r.Steps <= 2:
		return "2PC / XA"
	case r.NeedIsolation:
		return "TCC"
	case r.Steps >= 3 && r.Compensable:
		return "Saga"
	default:
		return "本地消息表 + 对账"
	}
}

func main() {
	cases := []struct {
		name string
		r    Requirement
		want string
	}{
		{"同库两表转账", Requirement{Steps: 2}, "本地事务"},
		{"支付回调通知商户", Requirement{CrossService: true, ThirdParty: true, OnlyNotify: true, Steps: 1},
			"最大努力通知 + 对账"},
		{"机票 + 酒店 + 租车", Requirement{CrossService: true, Steps: 3, Compensable: true}, "Saga"},
		{"下单扣库存（防超卖）", Requirement{CrossService: true, NeedIsolation: true, Steps: 2, Compensable: true}, "TCC"},
		{"两个库短事务且都支持 XA", Requirement{CrossService: true, XAReady: true, Steps: 2}, "2PC / XA"},
		{"订单成功后发积分", Requirement{CrossService: true, OnlyNotify: true, Steps: 2}, "本地消息表 / 事务消息"},
		{"第三方开票（不可补偿）", Requirement{CrossService: true, ThirdParty: true, Steps: 4, Compensable: false},
			"Saga（第三方步骤排最后）"},
		{"无隔离要求的三步协同", Requirement{CrossService: true, Steps: 3, Compensable: true}, "Saga"},
		{"不可补偿且无需隔离的多步", Requirement{CrossService: true, Steps: 3}, "本地消息表 + 对账"},
	}

	fmt.Println("== 九个约束组合走判定器 ==")
	failed := 0
	for _, c := range cases {
		got := choose(c.r)
		mark := "✓"
		if got != c.want {
			mark = "✗"
			failed++
		}
		fmt.Printf("%s %-22s → %s\n", mark, c.name, got)
	}
	fmt.Printf("\n%d/%d 通过\n", len(cases)-failed, len(cases))

	// 同一场景三条路线的手算账：1000 TPS、单 SKU 1000 件、每服务 20ms、跨机房 RTT 2ms。
	const tps = 1000
	const stock = 1000
	const hold2pcMS = 20*3 + 2*2 + 2 // 三个服务各 20ms，两次跨机房 RTT 各 2ms，另一次本地 2ms
	queued := tps * hold2pcMS / 1000
	perLine := 1000 / hold2pcMS
	frozen := tps * 200 / 1000 // TCC 预留窗口 200ms
	fmt.Println("\n== 同一场景三条路线 ==")
	fmt.Printf("2PC  持锁 %dms → 排队约 %d 个事务，单行上限约 %d TPS\n", hold2pcMS, queued, perLine)
	fmt.Printf("TCC  预留窗口 200ms → 冻结 %d 件（占 %d 件库存的 %d%%）\n", frozen, stock, frozen*100/stock)
	fmt.Printf("本地消息表 异步扣减 → 冻结 0 件，但存在「已下单未扣库存」窗口\n")
}
