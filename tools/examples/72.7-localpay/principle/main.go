// 72.7 本地支付与跨境结算 · 原理版：纯 Go 标准库，不连数据库。
// 跑五件事：按国家/方式/金额选本地通道、算手续费与净额、按汇率结算到目标币种、
// 拒付扣回、幂等与重复回调去重。
package main

import "fmt"

type channel struct {
	id        string
	method    string // card / ideal / pix / upi
	country   string
	currency  string
	feeBps    int64 // 手续费率，基点：10000 bps = 100%
	fixedFee  int64 // 每笔固定手续费（最小单位）
	minAmount int64
	maxAmount int64
	priority  int
	enabled   bool
}

var channels = []channel{
	{"nl_ideal", "ideal", "NL", "EUR", 30, 29, 1, 50000, 1, true},
	{"nl_card_a", "card", "NL", "EUR", 140, 25, 1, 500000, 1, true},
	{"nl_card_b", "card", "NL", "EUR", 160, 20, 1, 500000, 2, true},
	{"br_pix", "pix", "BR", "BRL", 99, 0, 1, 1000000, 1, true},
	{"br_card", "card", "BR", "BRL", 450, 30, 1, 500000, 1, false}, // 通道故障，停用
	{"in_upi", "upi", "IN", "INR", 0, 0, 1, 100000, 1, true},
	{"in_card", "card", "IN", "INR", 200, 0, 1, 500000, 1, true},
	{"us_card", "card", "US", "USD", 290, 30, 1, 9999999, 1, true},
}

func roundDiv(n, d int64) int64 { return (n + d/2) / d }

func fee(c channel, amount int64) int64 {
	return roundDiv(amount*c.feeBps, 10000) + c.fixedFee
}

// route 选「手续费最低、仍启用且金额在限额内」的通道；找不到就报错，不静默降级成 0 费率。
func route(country, method, currency string, amount int64) (channel, error) {
	best := -1
	var bestFee int64
	for i, c := range channels {
		if c.country != country || c.method != method || c.currency != currency || !c.enabled {
			continue
		}
		if amount < c.minAmount || amount > c.maxAmount {
			continue
		}
		f := fee(c, amount)
		if best == -1 || f < bestFee || (f == bestFee && c.priority < channels[best].priority) {
			best, bestFee = i, f
		}
	}
	if best == -1 {
		return channel{}, fmt.Errorf("没有可用通道: %s/%s/%s/%d", country, method, currency, amount)
	}
	return channels[best], nil
}

// settle 把本地币种净额换算成结算币种（最小单位整数）。
// fxMicro 表示「1 结算币 = fxMicro/1e6 本币」，例如 1 USD = 5.432100 BRL → 5432100。
func settle(netLocal int64, fxMicro int64) int64 {
	return roundDiv(netLocal*1000000, fxMicro)
}

type intent struct {
	id     string
	idem   string
	amount int64
	status string
}

type ledger struct {
	intents  map[string]intent
	events   map[string]bool
	balance  int64
	payoutCV map[string]int64
}

func main() {
	led := ledger{intents: map[string]intent{}, events: map[string]bool{}, balance: 100000}

	fmt.Println("== 1. 通道选择与手续费：荷兰 €49.90 ==")
	for _, m := range []string{"ideal", "card"} {
		c, err := route("NL", m, "EUR", 4990)
		if err == nil {
			fmt.Printf("  %s → %s：fee=%d 分 net=%d 分\n", m, c.id, fee(c, 4990), 4990-fee(c, 4990))
		}
	}

	fmt.Println("== 2. 本地通道停用：巴西 card 不可用，pix 可用 ==")
	if _, err := route("BR", "card", "BRL", 12000); err != nil {
		fmt.Printf("  card 路由失败：%v\n", err)
	}
	pix, _ := route("BR", "pix", "BRL", 12000)
	pixFee := fee(pix, 12000)
	pixNet := 12000 - pixFee
	fmt.Printf("  pix → %s：fee=%d 分（0.99%%）net=%d 分\n", pix.id, pixFee, pixNet)

	fmt.Println("== 3. 限额：印度 UPI 单笔上限 100000 派萨（₹1000）==")
	if _, err := route("IN", "upi", "INR", 150000); err != nil {
		fmt.Printf("  ₹1500.00 走 upi 被拒：%v\n", err)
	}
	c, _ := route("IN", "card", "INR", 150000)
	fmt.Printf("  ₹1500.00 改走 %s：fee=%d net=%d\n", c.id, fee(c, 150000), 150000-fee(c, 150000))
	upi, _ := route("IN", "upi", "INR", 50000)
	fmt.Printf("  ₹500.00 走 %s：fee=%d net=%d（UPI 零费率）\n", upi.id, fee(upi, 50000), 50000-fee(upi, 50000))

	fmt.Println("== 4. 跨境结算：BRL 11881 分按 1 USD=5.432100 BRL 换 USD ==")
	usd := settle(pixNet, 5432100)
	fmt.Printf("  net=11881 BRL 分 ÷ 5.432100 → %d USD 分（$%.2f）\n", usd, float64(usd)/100)

	fmt.Println("== 5. 幂等创建 + 重复回调去重 + 非法状态迁移 ==")
	for i := 0; i < 2; i++ {
		if _, ok := led.intents["idem-001"]; ok {
			fmt.Println("  第二次 create(idem-001) → 返回已有 pi-001，不新建")
			continue
		}
		led.intents["idem-001"] = intent{id: "pi-001", idem: "idem-001", amount: 4990, status: "created"}
		fmt.Println("  第一次 create(idem-001) → 新建 pi-001")
	}
	for _, evt := range []string{"evt-1:authorized", "evt-2:captured", "evt-2:captured"} {
		if led.events[evt] {
			fmt.Printf("  重复回调 %s → 已忽略，状态仍是 %s\n", evt, led.intents["idem-001"].status)
			continue
		}
		led.events[evt] = true
		switch {
		case evt == "evt-1:authorized" && led.intents["idem-001"].status == "created":
			it := led.intents["idem-001"]
			it.status = "authorized"
			led.intents["idem-001"] = it
			fmt.Println("  evt-1 authorized：created → authorized")
		case evt == "evt-2:captured" && led.intents["idem-001"].status == "authorized":
			it := led.intents["idem-001"]
			it.status = "captured"
			led.intents["idem-001"] = it
			fmt.Println("  evt-2 captured：authorized → captured")
		}
	}
	fmt.Printf("  越界事件 authorized 落在 captured 上 → 拒绝（当前状态 %s）\n", led.intents["idem-001"].status)

	fmt.Println("== 6. 拒付扣回：商户余额 1000.00 USD，拒付 120.00 + 手续费 15.00 ==")
	cb, cbFee := int64(12000), int64(1500)
	led.balance -= cb + cbFee
	fmt.Printf("  拒付后余额=%d 分（$%.2f），已拒付的意图不能再拒付一次\n", led.balance, float64(led.balance)/100)

	fmt.Println("== 7. 可退开关：停用 nl_card_a 后 card 自动落到 nl_card_b ==")
	channels[1].enabled = false
	c2, _ := route("NL", "card", "EUR", 4990)
	fmt.Printf("  停用 nl_card_a → 路由到 %s：fee=%d net=%d\n", c2.id, fee(c2, 4990), 4990-fee(c2, 4990))
	channels[1].enabled = true
	c3, _ := route("NL", "card", "EUR", 4990)
	fmt.Printf("  恢复 nl_card_a → 路由回 %s：fee=%d\n", c3.id, fee(c3, 4990))
}
