package main

import (
	"fmt"
	"math"
	"time"
)

// 演示口径：金额单位是分；等额本息；月利率 1.00%（100 基点）；罚息日利率 0.05%（5 基点/日）；
// 还款顺序 罚息 → 利息 → 本金；日期全部是固定输入，不读系统时钟。
const (
	penaltyBpsPerDay = 5
	dateLayout       = "2006-01-02"
)

type installment struct {
	seq                 int
	dueDate             string
	principal, interest int64
	dueCents, paid, pen int64
	status              string // OPEN / PARTIAL / PAID
}

type loan struct {
	no, cust           string
	principal, balance int64
	term, rateBps      int
	status             string // APPLIED / APPROVED / DISBURSED / SETTLED / WRITTEN_OFF
	schedule           []*installment
}

type credit struct {
	limit, used int64
	loan        *loan
	reqs        map[string]string // 还款流水号 -> 首次处理结果
	reports     map[string]string // loan|period -> 批次号
	events      []string
	loanSeq     int
}

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }
func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func (c *credit) event(at, action, detail string) {
	c.events = append(c.events, fmt.Sprintf("%s %s %s", at, action, detail))
}

func (c *credit) apply(cust string, amount int64, term, rateBps int, at string) string {
	if amount > c.limit-c.used {
		return fmt.Sprintf("%s apply %s 拒绝：EXCEED_LIMIT，金额 %s > 可用额度 %s", at, cust, yuan(amount), yuan(c.limit-c.used))
	}
	c.loanSeq++
	no := fmt.Sprintf("L-2026-%03d", c.loanSeq)
	c.loan = &loan{no: no, cust: cust, principal: amount, balance: amount, term: term, rateBps: rateBps, status: "APPLIED"}
	c.event(at, "apply", fmt.Sprintf("%s cust=%s amount=%s term=%d rate=%.2f%%/月", no, cust, yuan(amount), term, float64(rateBps)/100))
	return fmt.Sprintf("%s apply %s APPLIED：申请 %s 元，%d 期，月利率 %.2f%%", at, no, yuan(amount), term, float64(rateBps)/100)
}

func (c *credit) approve(no, approver, at string) string {
	l := c.loan
	if l == nil || l.no != no || l.status != "APPLIED" {
		return fmt.Sprintf("%s approve %s 拒绝：只有 APPLIED 能审批", at, no)
	}
	l.status = "APPROVED"
	c.event(at, "approve", "approver="+approver)
	return fmt.Sprintf("%s approve %s APPLIED → APPROVED（审批人 %s）", at, no, approver)
}

func pmtCents(p int64, rateBps, n int) int64 {
	i := float64(rateBps) / 10000
	f := math.Pow(1+i, float64(n))
	return int64(math.Round(float64(p) * i * f / (f - 1)))
}

func (c *credit) disburse(no, req, at string) string {
	l := c.loan
	if l == nil || l.no != no {
		return fmt.Sprintf("%s disburse %s 拒绝：借据不存在", at, no)
	}
	if l.status != "APPROVED" {
		return fmt.Sprintf("%s disburse %s 拒绝：当前状态 %s，只有 APPROVED 能放款", at, no, l.status)
	}
	if c.used+l.principal > c.limit {
		return fmt.Sprintf("%s disburse %s 拒绝：超过授信额度", at, no)
	}
	c.used += l.principal
	l.status = "DISBURSED"
	pmt := pmtCents(l.principal, l.rateBps, l.term)
	bal := l.principal
	var totalInt int64
	start := day(at)
	for k := 1; k <= l.term; k++ {
		ins := int64(math.Round(float64(bal) * float64(l.rateBps) / 10000))
		var prin, pay int64
		if k == l.term {
			prin, pay = bal, bal+ins
		} else {
			prin, pay = pmt-ins, pmt
		}
		bal -= prin
		totalInt += ins
		l.schedule = append(l.schedule, &installment{
			seq: k, dueDate: start.AddDate(0, k, 0).Format(dateLayout),
			principal: prin, interest: ins, dueCents: pay, status: "OPEN",
		})
	}
	c.event(at, "disburse", fmt.Sprintf("req=%s amount=%s balance=%s", req, yuan(l.principal), yuan(l.balance)))
	last := l.schedule[len(l.schedule)-1]
	return fmt.Sprintf("%s disburse %s APPROVED → DISBURSED：放款 %s，生成 %d 期计划，月供 %s，总利息 %s（尾期 %s）",
		at, no, yuan(l.principal), l.term, yuan(pmt), yuan(totalInt), yuan(last.dueCents))
}

func (c *credit) firstOpen(l *loan) *installment {
	for _, s := range l.schedule {
		if s.paid < s.dueCents {
			return s
		}
	}
	return nil
}

func (c *credit) repay(no string, amount int64, repayNo, paidAt string) string {
	l := c.loan
	if r, ok := c.reqs[repayNo]; ok {
		return fmt.Sprintf("%s repay %s 幂等：流水 %s 已处理（%s）", paidAt, no, repayNo, r)
	}
	if l == nil || l.no != no {
		return fmt.Sprintf("%s repay %s 拒绝：借据不存在", paidAt, no)
	}
	if l.status == "SETTLED" || l.status == "WRITTEN_OFF" {
		return fmt.Sprintf("%s repay %s 拒绝：借据状态 %s，不走正常还款", paidAt, no, l.status)
	}
	s := c.firstOpen(l)
	if s == nil {
		return fmt.Sprintf("%s repay %s 拒绝：没有未还期次", paidAt, no)
	}
	unpaid := s.dueCents - s.paid
	days := int(day(paidAt).Sub(day(s.dueDate)).Hours() / 24)
	pen := int64(0)
	if days > 0 {
		pen = int64(math.Round(float64(unpaid) * penaltyBpsPerDay * float64(days) / 10000))
	}
	left := amount
	penApply := min64(left, pen)
	left -= penApply
	toDue := min64(left, unpaid)
	oldIntPaid := min64(s.paid, s.interest)
	newPaid := s.paid + toDue
	newIntPaid := min64(newPaid, s.interest)
	prinPaid := toDue - (newIntPaid - oldIntPaid)
	if newPaid == s.dueCents {
		s.status = "PAID"
	} else if newPaid > 0 {
		s.status = "PARTIAL"
	}
	s.paid = newPaid
	s.pen += penApply
	l.balance -= prinPaid
	if allPaid(l) {
		l.status = "SETTLED"
	}
	c.reqs[repayNo] = fmt.Sprintf("第%d期 %s", s.seq, s.status)
	c.event(paidAt, "repay", fmt.Sprintf("%s seq=%d amt=%s penalty=%s principal=%s balance=%s",
		repayNo, s.seq, yuan(amount), yuan(penApply), yuan(prinPaid), yuan(l.balance)))
	return fmt.Sprintf("%s repay %s（流水 %s，金额 %s）：第 %d 期 %s，逾期 %d 天，罚息 %s，冲利息 %s、本金 %s，剩余本金 %s，该期还差 %s",
		paidAt, no, repayNo, yuan(amount), s.seq, s.status, maxInt(0, days), yuan(penApply),
		yuan(newIntPaid-oldIntPaid), yuan(prinPaid), yuan(l.balance), yuan(s.dueCents-s.paid))
}

func (c *credit) classify(no, asOf string) string {
	l := c.loan
	s := c.firstOpen(l)
	if s == nil {
		return fmt.Sprintf("%s classify %s：无逾期，正常（已结清）", asOf, no)
	}
	days := int(day(asOf).Sub(day(s.dueDate)).Hours() / 24)
	if days <= 0 {
		return fmt.Sprintf("%s classify %s：正常（未逾期）", asOf, no)
	}
	class := "关注"
	switch {
	case days > 180:
		class = "损失"
	case days > 90:
		class = "可疑"
	case days > 30:
		class = "次级"
	}
	return fmt.Sprintf("%s classify %s：第 %d 期逾期 %d 天 → 五级分类「%s」（演示阈值：1–30 关注 / 31–90 次级 / 91–180 可疑 / >180 损失）",
		asOf, no, s.seq, days, class)
}

func (c *credit) writeOff(no, approval, asOf string) string {
	l := c.loan
	if l.status != "DISBURSED" {
		return fmt.Sprintf("%s write_off %s 拒绝：状态 %s 不能核销", asOf, no, l.status)
	}
	s := c.firstOpen(l)
	days := int(day(asOf).Sub(day(s.dueDate)).Hours() / 24)
	if days <= 180 {
		return fmt.Sprintf("%s write_off %s 拒绝：逾期 %d 天，未满 180 天，不满足核销条件", asOf, no, days)
	}
	amt := l.balance
	l.status = "WRITTEN_OFF"
	c.event(asOf, "write_off", fmt.Sprintf("approval=%s principal_loss=%s note=账销案存", approval, yuan(amt)))
	return fmt.Sprintf("%s write_off %s DISBURSED → WRITTEN_OFF（审批 %s，核销本金 %s，账销案存：债权不灭失，后续走追索）",
		asOf, no, approval, yuan(amt))
}

func (c *credit) report(no, period, batch, at string) string {
	key := no + "|" + period
	if b, ok := c.reports[key]; ok {
		return fmt.Sprintf("%s credit_report %s %s 幂等：本期已由批次 %s 报送", at, no, period, b)
	}
	c.reports[key] = batch
	l := c.loan
	days := 0
	if s := c.firstOpen(l); s != nil {
		days = maxInt(0, int(day(at).Sub(day(s.dueDate)).Hours()/24))
	}
	c.event(at, "credit_report", fmt.Sprintf("period=%s batch=%s overdue_days=%d", period, batch, days))
	return fmt.Sprintf("%s credit_report %s period=%s 报送批次 %s（截至当日逾期 %d 天）", at, no, period, batch, days)
}

func allPaid(l *loan) bool {
	for _, s := range l.schedule {
		if s.paid < s.dueCents {
			return false
		}
	}
	return true
}
func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func main() {
	c := &credit{limit: 10_000_000, reqs: map[string]string{}, reports: map[string]string{}}

	fmt.Println("== 1) 授信与放款：超额拒绝、放款扣额度、重复放款拒绝 ==")
	fmt.Println(c.apply("C001", 12_000_000, 12, 100, "2026-01-05"))
	fmt.Println(c.apply("C001", 10_000_000, 12, 100, "2026-01-05"))
	fmt.Println(c.approve("L-2026-001", "审批人A-01", "2026-01-06"))
	fmt.Println(c.disburse("L-2026-001", "disb-001", "2026-01-07"))
	fmt.Println(c.disburse("L-2026-001", "disb-002", "2026-01-07"))
	fmt.Printf("  授信额度 %s，已用 %s，剩余 %s\n", yuan(c.limit), yuan(c.used), yuan(c.limit-c.used))

	fmt.Println("== 2) 还款、罚息与逾期分类 ==")
	fmt.Println(c.repay("L-2026-001", 888_488, "rp-001", "2026-02-07"))
	fmt.Println(c.repay("L-2026-001", 892_042, "rp-002", "2026-03-15"))
	fmt.Println(c.repay("L-2026-001", 892_042, "rp-002", "2026-03-15"))
	fmt.Println(c.classify("L-2026-001", "2026-04-08"))
	fmt.Println(c.classify("L-2026-001", "2026-05-08"))
	fmt.Println(c.repay("L-2026-001", 500_000, "rp-003", "2026-06-10"))
	fmt.Println(c.classify("L-2026-001", "2026-06-10"))

	fmt.Println("== 3) 征信报送：按借据+账期幂等 ==")
	fmt.Println(c.report("L-2026-001", "2026-05", "CR-2026-05", "2026-06-05"))
	fmt.Println(c.report("L-2026-001", "2026-05", "CR-2026-05", "2026-06-05"))

	fmt.Println("== 4) 核销：未满 180 天拒绝、满 180 天核销、核销后不再走正常还款 ==")
	fmt.Println(c.writeOff("L-2026-001", "WO-2026-01", "2026-09-15"))
	fmt.Println(c.classify("L-2026-001", "2026-09-15"))
	fmt.Println(c.writeOff("L-2026-001", "WO-2026-01", "2026-12-31"))
	fmt.Println(c.repay("L-2026-001", 100_000, "rp-004", "2027-01-10"))

	fmt.Println("== 汇总 ==")
	fmt.Printf("  借据 %s 状态 %s，剩余本金 %s，计划 %d 期，台账事件 %d 条\n",
		c.loan.no, c.loan.status, yuan(c.loan.balance), len(c.loan.schedule), len(c.events))
	for _, e := range c.events {
		fmt.Println("    " + e)
	}
}
