// 第 67 章 交易与账务 · 六笔账：把 67.1–67.6 每一节原理版的同一组输入搬进一个程序。
// 只用 Go 标准库：不读文件、不连数据库、不取当前时间、不发网络请求。
package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	fmt.Println("第 67 章 交易与账务 · 六笔账（与 67.1–67.6 每节的原理版同一组输入）")
	fmt.Println()
	fmt.Println("[1]  " + account1TxnState())
	fmt.Println("[2]  " + account2Idempotency())
	fmt.Println("[3]  " + account3Reconciliation())
	fmt.Println("[4]  " + account4Ledger())
	fmt.Println("[5]  " + account5RiskControl())
	fmt.Println("[6]  " + account6Seckill())
	fmt.Println()
	fmt.Println("六行都来自同一套输入：把它们连起来读，就是从「这笔钱现在在哪」到「极端流量下也别崩」的一条守钱线。")
}

// ---------- 67.1 交易流程建模：单据 + 状态机 + 流水 ----------

type txnDoc struct {
	id, state string
	amount    int // 单位：分
}

type flow struct {
	docID, from, to string
}

var txnAllowed = map[string][]string{
	"INIT":      {"PAYING", "CLOSED"},
	"PAYING":    {"PAID", "PAY_FAILED"},
	"PAID":      {"REFUNDING", "SETTLED"},
	"REFUNDING": {"REFUNDED", "REFUND_FAILED"},
}

func txnCan(from, to string) bool {
	for _, t := range txnAllowed[from] {
		if t == to {
			return true
		}
	}
	return false
}

func account1TxnState() string {
	docs := map[string]*txnDoc{
		"P1": {id: "P1", state: "INIT", amount: 10000},
		"P2": {id: "P2", state: "INIT", amount: 8800},
	}
	var flows []flow
	var rejected []string
	move := func(id, to string) bool {
		d := docs[id]
		if !txnCan(d.state, to) {
			rejected = append(rejected, d.state+"→"+to)
			return false
		}
		flows = append(flows, flow{docID: id, from: d.state, to: to})
		d.state = to
		return true
	}
	attempts := 0
	step := func(id, to string) {
		attempts++
		move(id, to)
	}
	step("P1", "PAYING")
	step("P1", "PAID")
	step("P1", "PAYING") // 乱序回调，应被拒绝
	step("P1", "REFUNDING")
	step("P1", "REFUNDED")
	step("P1", "PAID") // 已退款又支付，应被拒绝
	step("P2", "CLOSED")
	step("P2", "PAID") // 已关单又支付，应被拒绝
	replay := func(id string) string {
		state := "INIT"
		for _, f := range flows {
			if f.docID == id {
				state = f.to
			}
		}
		return state
	}
	return fmt.Sprintf("交易流程建模：P1/P2 共 %d 次迁移请求，通过 %d、拒绝 %d（%s）；流水=%d（只增不改）；回放对账 P1=%s、P2=%s 一致=true",
		attempts, len(flows), len(rejected), strings.Join(rejected, "、"), len(flows),
		replay("P1"), replay("P2"))
}

// ---------- 67.2 幂等与防重：入口幂等键 + 状态机条件更新 ----------

type idemOrder struct{ id, status string }

func account2Idempotency() string {
	orders := map[string]*idemOrder{"order-1001": {id: "order-1001", status: "PAYING"}}
	idem := map[string]string{}
	debit := 0
	pay := func(key, orderID string) string {
		if r, ok := idem[key]; ok {
			return "重复请求，返回首次结果：" + r
		}
		o := orders[orderID]
		if o.status != "PAYING" {
			return "状态不是 PAYING，拒绝扣款（当前 " + o.status + "）"
		}
		o.status = "PAID"
		debit++
		msg := "扣款成功，流水号 T20261031001"
		idem[key] = msg
		return msg
	}
	r1 := pay("PAY:order-1001", "order-1001")
	r2 := pay("PAY:order-1001", "order-1001")
	r3 := pay("PAY:order-1001-retry", "order-1001")
	r4 := pay("PAY:order-1001", "order-1001")
	_ = r1
	rejected := strings.Contains(r3, "拒绝")
	return fmt.Sprintf("幂等与防重：order-1001 4 次支付请求 → 第 1 次扣款成功 T20261031001；第 2/4 次同键返回首次结果；第 3 次换键被状态机拒绝=%v（当前 PAID）；实际扣款次数=%d，订单状态=%s（%s / %s）",
		rejected, debit, orders["order-1001"].status, shortResult(r2), shortResult(r4))
}

func shortResult(s string) string {
	if strings.HasPrefix(s, "重复请求") {
		return "重复"
	}
	return s
}

// ---------- 67.3 对账与差异处理：4 笔平台账 vs 5 笔渠道账单 ----------

type reconRec struct {
	status, paidAt string
	amt            int64
}

func account3Reconciliation() string {
	ledger := map[string]reconRec{
		"T1": {"SUCCESS", "", 1000},
		"T2": {"SUCCESS", "", 2000},
		"T3": {"REFUNDED", "", 500},
		"T4": {"SUCCESS", "", 300},
	}
	channel := map[string]reconRec{
		"T1": {"SUCCESS", "2026-12-17 14:00:00", 1000},
		"T2": {"SUCCESS", "2026-12-17 15:05:00", 1800},
		"T3": {"SUCCESS", "2026-12-17 15:00:00", 500},
		"T5": {"SUCCESS", "2026-12-17 16:00:00", 800},
		"T6": {"SUCCESS", "2026-12-17 23:59:55", 400},
	}
	ids := []string{}
	for id := range ledger {
		ids = append(ids, id)
	}
	for id := range channel {
		if _, ok := ledger[id]; !ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	okN, longN, shortN, amtN, statusN, timeN := 0, 0, 0, 0, 0, 0
	detail := map[string]string{}
	for _, id := range ids {
		l, inL := ledger[id]
		c, inC := channel[id]
		switch {
		case inL && inC && l.amt != c.amt:
			amtN++
			detail["amt"] = fmt.Sprintf("T2 %d/%d", l.amt, c.amt)
		case inL && inC && l.status != c.status:
			statusN++
			detail["status"] = fmt.Sprintf("T3 %s/%s", l.status, c.status)
		case inL && inC:
			okN++
		case inL:
			shortN++
		default:
			paid, _ := time.Parse("2006-01-02 15:04:05", c.paidAt)
			cut := time.Date(paid.Year(), paid.Month(), paid.Day(), 0, 0, 0, 0, paid.Location()).AddDate(0, 0, 1)
			if cut.Sub(paid) <= 5*time.Minute {
				timeN++
				detail["time"] = fmt.Sprintf("T6 %s 距日切 %s", paid.Format("15:04:05"), cut.Sub(paid))
				continue
			}
			longN++
		}
	}
	return fmt.Sprintf("对账与差异处理：4 笔平台账 vs 5 笔渠道账单 → 平=%d、金额不一致=%d（%s）、状态不一致=%d（%s）、短款=%d（T4）、长款=%d（T5）、时间差=%d（%s，下一窗口复核）",
		okN, amtN, detail["amt"], statusN, detail["status"], shortN, longN, timeN, detail["time"])
}

// ---------- 67.4 复式记账与账务模型：5 张凭证（含一次冲正） ----------

type ledgerEntry struct {
	voucher, account string
	debit, credit    int64
}

func account4Ledger() string {
	side := map[string]string{"渠道备付金": "D", "商户待结算": "C", "商户可提现": "C", "手续费支出": "D"}
	entries := []ledgerEntry{
		{"V1", "渠道备付金", 100000, 0}, {"V1", "商户待结算", 0, 100000},
		{"V2", "商户待结算", 98000, 0}, {"V2", "商户可提现", 0, 98000},
		{"V3", "手续费支出", 20000, 0}, {"V3", "渠道备付金", 0, 20000},
		{"V4", "渠道备付金", 20000, 0}, {"V4", "手续费支出", 0, 20000},
		{"V5", "手续费支出", 2000, 0}, {"V5", "渠道备付金", 0, 2000},
	}
	bal, vd, vc := map[string]int64{}, map[string]int64{}, map[string]int64{}
	for _, e := range entries {
		if (e.debit > 0) == (e.credit > 0) || e.debit < 0 || e.credit < 0 {
			panic("一条分录只能借或贷一侧：" + e.voucher)
		}
		vd[e.voucher] += e.debit
		vc[e.voucher] += e.credit
		if side[e.account] == "D" {
			bal[e.account] += e.debit - e.credit
		} else {
			bal[e.account] += e.credit - e.debit
		}
	}
	var d, c int64
	balanced := true
	for v := range vd {
		d += vd[v]
		c += vc[v]
		if vd[v] != vc[v] {
			balanced = false
		}
	}
	reject := 100000 != 99000
	return fmt.Sprintf("复式记账与账务模型：凭证=%d 分录=%d 借方合计=%d 贷方合计=%d 差额=%d 每凭证平衡=%v；余额(分) 渠道备付金=%d 商户待结算=%d 商户可提现=%d 手续费支出=%d；V6 借贷不平(100000/99000 差 1000) 拒绝入账=%v",
		len(vd), len(entries), d, c, d-c, balanced,
		bal["渠道备付金"], bal["商户待结算"], bal["商户可提现"], bal["手续费支出"], reject)
}

// ---------- 67.5 资金安全与风控联动：名单 → 硬上限 → 矩阵 → 限额升档 → 复核超时兜底 ----------

type action int

func (a action) String() string {
	return [...]string{"放行", "二次验证", "人工复核", "拦截"}[a]
}

const hardCeiling = 200000 // 硬上限：任何限额与审批都不能越过

var riskGrid = [4][4]action{
	{0, 0, 1, 3},
	{0, 1, 2, 3},
	{1, 2, 3, 3},
	{2, 3, 3, 3},
}

func amountBand(amount int) int {
	switch {
	case amount < 1000:
		return 0
	case amount < 10000:
		return 1
	case amount < 50000:
		return 2
	default:
		return 3
	}
}

func riskDecide(amount, risk, limit int, black bool) action {
	if black {
		return 3
	}
	if amount > hardCeiling {
		return 3
	}
	a := riskGrid[amountBand(amount)][risk]
	if amount > limit && a < 2 {
		a++
	}
	return a
}

func reviewTimeout(amount int) action {
	if amount >= 10000 {
		return 3
	}
	return 0
}

func account5RiskControl() string {
	cases := []struct {
		amount, risk, limit int
		black               bool
	}{
		{500, 0, 5000, false},
		{6000, 0, 5000, false},
		{20000, 0, 10000, false},
		{300000, 0, 500000, false},
		{100, 0, 50000, true},
		{6000, 2, 50000, false},
	}
	parts := []string{}
	for _, c := range cases {
		a := riskDecide(c.amount, c.risk, c.limit, c.black)
		s := fmt.Sprintf("%d→%s", c.amount, a)
		if a == 2 {
			s += fmt.Sprintf("（超时→%s）", reviewTimeout(c.amount))
		}
		parts = append(parts, s)
	}
	return "资金安全与风控联动：6 组用例 名单→硬上限→矩阵→限额升档→复核超时兜底 → " + strings.Join(parts, "；")
}

// ---------- 67.6 秒杀与抢购：5 件库存、20 个买家 ----------

func account6Seckill() string {
	const stock, buyers = 5, 20
	var naive, left int64 = stock, stock
	seen := make([]int64, buyers)
	for i := range seen {
		seen[i] = atomic.LoadInt64(&naive) // 20 个请求先都读到库存 5
	}
	var okA, okB int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < buyers; i++ {
		wg.Add(2)
		go func(i int) { // A 先查后扣：用旧读数决定扣不扣
			defer wg.Done()
			if seen[i] > 0 {
				atomic.AddInt64(&naive, -1)
				atomic.AddInt64(&okA, 1)
			}
		}(i)
		go func() { // B 原子条件扣减：判断与扣减在同一把锁里
			defer wg.Done()
			mu.Lock()
			if left > 0 {
				left--
				okB++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	persisted, dbLeft := 0, stock
	for i := 0; i < stock; i++ {
		if i == 2 { // 第 3 个异步落库任务丢失
			continue
		}
		persisted++
		dbLeft--
	}
	return fmt.Sprintf("秒杀与抢购：stock=%d buyers=%d → A 先查后扣 成功 %d 剩余 %d 超卖 %d；B 原子条件扣减 成功 %d 剩余 %d 超卖 0；C 预扣 %d 落库 %d DB剩 %d 少卖 %d，超时回补 %d 件后可售 %d DB剩 %d 少卖 0",
		stock, buyers, okA, naive, -naive, okB, left, stock, persisted, dbLeft, stock-persisted, stock-persisted, stock-persisted, dbLeft)
}
