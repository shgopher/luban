// 74.10 广告结算与财务 · 原理版（纯 Go 标准库）
// 只演示广告结算主链路：月消耗出账、超额累进返点、调账（制单/复核分离）、
// 冲销调账、开票幂等、坏账计提。金额一律用「分」做整数运算。
package main

import (
	"fmt"
	"math"
)

const (
	tier1Threshold int64 = 50000000 // 50 万元（分）以内 3%
	tier2Threshold int64 = 100000000
)

func rebateFor(gross int64) int64 {
	var r int64
	if gross <= 0 {
		return 0
	}
	// 第一档：0 ~ 50 万，3%
	first := gross
	if first > tier1Threshold {
		first = tier1Threshold
	}
	r += first * 3 / 100
	// 第二档：50 万 ~ 100 万，5%（超额累进，只对 50 万以上部分）
	if gross > tier1Threshold {
		second := gross - tier1Threshold
		if second > tier2Threshold-tier1Threshold {
			second = tier2Threshold - tier1Threshold
		}
		r += second * 5 / 100
	}
	return r
}

type Statement struct {
	ID           int
	Advertiser   string
	Month        string
	Gross        int64
	Adjusted     int64 // gross + 已通过调账
	Rebate       int64
	Net          int64
	State        string // open / invoiced
	InvoiceNo    string
	InvoiceCents int64
}

type Adjustment struct {
	ID       int
	StmtID   int
	Amount   int64 // 正数加账单，负数减账单
	Reason   string
	Maker    string
	Checker  string
	State    string // pending / approved / rejected
	Reversed bool
	Reversal int // 冲销它的调账单 ID
}

type BadDebt struct {
	ID     int
	StmtID int
	Pct    int
	Amount int64
}

type Finance struct {
	stmts    map[int]*Statement
	adjs     map[int]*Adjustment
	bads     []*BadDebt
	nextStmt int
	nextAdj  int
	nextBad  int
}

func NewFinance() *Finance {
	return &Finance{stmts: map[int]*Statement{}, adjs: map[int]*Adjustment{}, nextStmt: 1, nextAdj: 1, nextBad: 1}
}

func (f *Finance) IssueStatement(adv, month string, gross int64) (*Statement, error) {
	for _, s := range f.stmts {
		if s.Advertiser == adv && s.Month == month {
			return nil, fmt.Errorf(" advertiser %s 的 %s 月账单已存在 #%d，禁止重复出账", adv, month, s.ID)
		}
	}
	s := &Statement{ID: f.nextStmt, Advertiser: adv, Month: month, Gross: gross, State: "open"}
	f.nextStmt++
	f.recalc(s)
	f.stmts[s.ID] = s
	return s, nil
}

func (f *Finance) recalc(s *Statement) {
	delta := int64(0)
	for _, a := range f.adjs {
		if a.StmtID == s.ID && a.State == "approved" {
			delta += a.Amount
		}
	}
	s.Adjusted = s.Gross + delta
	s.Rebate = rebateFor(s.Adjusted)
	s.Net = s.Adjusted - s.Rebate
}

func (f *Finance) PostAdjustment(stmtID int, amount int64, reason, maker string) (*Adjustment, error) {
	s, ok := f.stmts[stmtID]
	if !ok {
		return nil, fmt.Errorf("账单不存在: %d", stmtID)
	}
	if s.State != "open" {
		return nil, fmt.Errorf("账单 #%d 已 %s，不能再调账", stmtID, s.State)
	}
	if amount == 0 {
		return nil, fmt.Errorf("调账金额不能为 0")
	}
	a := &Adjustment{ID: f.nextAdj, StmtID: stmtID, Amount: amount, Reason: reason, Maker: maker, State: "pending"}
	f.nextAdj++
	f.adjs[a.ID] = a
	return a, nil
}

func (f *Finance) DecideAdjustment(adjID int, checker string, approve bool) error {
	a, ok := f.adjs[adjID]
	if !ok {
		return fmt.Errorf("调账单不存在: %d", adjID)
	}
	if a.State != "pending" {
		return fmt.Errorf("调账单 #%d 已是 %s，不可重复审批", adjID, a.State)
	}
	if a.Maker == checker {
		return fmt.Errorf("制单人与复核人不能相同: %s", checker)
	}
	if !approve {
		a.State = "rejected"
		a.Checker = checker
		return nil
	}
	a.State = "approved"
	a.Checker = checker
	f.recalc(f.stmts[a.StmtID])
	return nil
}

func (f *Finance) ReverseAdjustment(adjID int, maker string) (*Adjustment, error) {
	a, ok := f.adjs[adjID]
	if !ok {
		return nil, fmt.Errorf("调账单不存在: %d", adjID)
	}
	if a.State != "approved" {
		return nil, fmt.Errorf("只有已通过调账单才能冲销: #%d 当前 %s", adjID, a.State)
	}
	if a.Reversed {
		return nil, fmt.Errorf("调账单 #%d 已被冲销过", adjID)
	}
	s := f.stmts[a.StmtID]
	if s.State != "open" {
		return nil, fmt.Errorf("账单 #%d 已 %s，不能冲销调账", s.ID, s.State)
	}
	r := &Adjustment{ID: f.nextAdj, StmtID: a.StmtID, Amount: -a.Amount, Reason: "冲销调账 #" + fmt.Sprint(adjID), Maker: maker, State: "pending"}
	f.nextAdj++
	f.adjs[r.ID] = r
	a.Reversed = true
	a.Reversal = r.ID
	return r, nil
}

func (f *Finance) IssueInvoice(stmtID int, invoiceNo string) error {
	s, ok := f.stmts[stmtID]
	if !ok {
		return fmt.Errorf("账单不存在: %d", stmtID)
	}
	if s.State != "open" {
		return fmt.Errorf("账单 #%d 已开票 %s，禁止重复开票", stmtID, s.InvoiceNo)
	}
	s.State = "invoiced"
	s.InvoiceNo = invoiceNo
	s.InvoiceCents = s.Net
	return nil
}

func (f *Finance) WriteBadDebt(stmtID int, pct int) (*BadDebt, error) {
	s, ok := f.stmts[stmtID]
	if !ok {
		return nil, fmt.Errorf("账单不存在: %d", stmtID)
	}
	if s.State != "invoiced" {
		return nil, fmt.Errorf("账单 #%d 尚未开票，不能计提坏账", stmtID)
	}
	if pct <= 0 || pct > 100 {
		return nil, fmt.Errorf("坏账计提比例 %d%% 超出 1..100", pct)
	}
	amt := int64(math.Round(float64(s.Net) * float64(pct) / 100))
	b := &BadDebt{ID: f.nextBad, StmtID: stmtID, Pct: pct, Amount: amt}
	f.nextBad++
	f.bads = append(f.bads, b)
	return b, nil
}

func yuan(cents int64) string {
	return fmt.Sprintf("%.2f 元", float64(cents)/100)
}

func main() {
	fmt.Println("=== 74.10 广告结算：出账、累进返点、调账、开票与坏账 ===")
	f := NewFinance()

	fmt.Println("\n1. 出账：广告主 AD1 2026-11 月消耗 100000000 分（1000000.00 元）")
	s, err := f.IssueStatement("AD1", "2026-11", 100000000)
	if err != nil {
		fmt.Println("出账失败:", err)
	} else {
		fmt.Printf("  账单 #%d：消耗 %s；累进返点 50 万×3%% + 50 万×5%% = %s（%d 分）；应付 %s\n",
			s.ID, yuan(s.Gross), yuan(s.Rebate), s.Rebate, yuan(s.Net))
	}
	if _, err := f.IssueStatement("AD1", "2026-11", 100000000); err != nil {
		fmt.Println("  失败路径·重复出账被拒:", err)
	}

	fmt.Println("\n2. 对账差异：渠道回传 998800.00 元，比平台少 1200.00 元，运营发起 -120000 分调账")
	adj1, _ := f.PostAdjustment(1, -120000, "渠道对账差异：11-28 漏计", "op_u")
	fmt.Printf("  调账单 #%d %d 分 state=%s\n", adj1.ID, adj1.Amount, adj1.State)
	if err := f.DecideAdjustment(1, "op_u", true); err != nil {
		fmt.Println("  失败路径·制单人自审被拒:", err)
	}
	if err := f.DecideAdjustment(1, "fin_m", true); err != nil {
		fmt.Println("  复核失败:", err)
	} else {
		fmt.Printf("  复核通过：消耗变为 %s，返点 %s，应付 %s\n", yuan(s.Adjusted), yuan(s.Rebate), yuan(s.Net))
	}

	fmt.Println("\n3. 驳回路径：再提一笔 -50000 分调账，复核人驳回，账单不变")
	adj2, _ := f.PostAdjustment(1, -50000, "重复计提差异", "op_u")
	_ = f.DecideAdjustment(adj2.ID, "fin_m", false)
	fmt.Printf("  调账单 #%d state=%s，账单应付仍为 %s\n", adj2.ID, adj2.State, yuan(s.Net))

	fmt.Println("\n4. 可退：冲销已通过的调账 #1，账单回到 960000.00 元；重复冲销被拒")
	rev, err := f.ReverseAdjustment(1, "fin_ops")
	if err != nil {
		fmt.Println("  冲销发起失败:", err)
	} else {
		fmt.Printf("  生成冲销单 #%d amount=%+d 分 state=%s\n", rev.ID, rev.Amount, rev.State)
	}
	if err := f.DecideAdjustment(rev.ID, "fin_m", true); err != nil {
		fmt.Println("  冲销复核失败:", err)
	} else {
		fmt.Printf("  冲销通过：账单应付回到 %s\n", yuan(s.Net))
	}
	if _, err := f.ReverseAdjustment(1, "fin_ops"); err != nil {
		fmt.Println("  失败路径·重复冲销被拒:", err)
	}

	fmt.Println("\n5. 重新登记正确差异 -120000 分并复核，最终应付 958860.00 元")
	adj4, _ := f.PostAdjustment(1, -120000, "渠道对账差异确认", "op_u")
	_ = f.DecideAdjustment(adj4.ID, "fin_m", true)
	fmt.Printf("  账单 #%d：实际消耗 %s，返点 %s，应付 %s\n", s.ID, yuan(s.Adjusted), yuan(s.Rebate), yuan(s.Net))

	fmt.Println("\n6. 开票：金额 958860.00 元；重复开票被拒")
	if err := f.IssueInvoice(1, "INV-2026-1101"); err != nil {
		fmt.Println("开票失败:", err)
	} else {
		fmt.Printf("  发票 %s 金额 %s state=%s\n", s.InvoiceNo, yuan(s.InvoiceCents), s.State)
	}
	if err := f.IssueInvoice(1, "INV-2026-1102"); err != nil {
		fmt.Println("  失败路径·重复开票被拒:", err)
	}

	fmt.Println("\n7. 坏账：代理商逾期 90 天，按 50% 计提；120% 计提被拒")
	bd, err := f.WriteBadDebt(1, 50)
	if err != nil {
		fmt.Println("坏账计提失败:", err)
	} else {
		fmt.Printf("  坏账计提 #%d：%d%% × %s = %s\n", bd.ID, bd.Pct, yuan(s.Net), yuan(bd.Amount))
	}
	if _, err := f.WriteBadDebt(1, 120); err != nil {
		fmt.Println("  失败路径·超比例计提被拒:", err)
	}

	fmt.Println("\n=== 最终状态 ===")
	fmt.Printf("  账单 #%d %s：消耗 %d 分，已通过调账后 %d 分，返点 %d 分，应付 %d 分，发票 %s\n",
		s.ID, s.Month, s.Gross, s.Adjusted, s.Rebate, s.Net, s.InvoiceNo)
	fmt.Printf("  调账单 %d 笔：approved=%d rejected=%d pending=%d\n",
		len(f.adjs), countAdj(f.adjs, "approved"), countAdj(f.adjs, "rejected"), countAdj(f.adjs, "pending"))
	for i := 1; i <= len(f.adjs); i++ {
		a := f.adjs[i]
		fmt.Printf("    #%d %+d 分 state=%s maker=%s checker=%s reversed=%v\n", a.ID, a.Amount, a.State, a.Maker, a.Checker, a.Reversed)
	}
	fmt.Printf("  坏账计提 %d 笔，合计 %d 分\n", len(f.bads), f.bads[0].Amount)
}

func countAdj(m map[int]*Adjustment, state string) int {
	n := 0
	for _, a := range m {
		if a.State == state {
			n++
		}
	}
	return n
}
