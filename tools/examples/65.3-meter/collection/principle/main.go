// 原理版（收款 / 催收 / 发票 / 税务）：纯 Go 标准库，不连数据库
// 跑法：go run ./collection/principle
package main

import (
	"fmt"
	"sort"
	"time"
)

func day(m, d int) time.Time { return time.Date(2026, time.Month(m), d, 0, 0, 0, 0, time.UTC) }

// taxOf 算含税总额里的税额：round(总额 × 税率 ÷ (10000 + 税率))，整数分四舍五入
func taxOf(total int64, rateBP int64) int64 {
	num := total * rateBP
	den := 10000 + rateBP
	return (num*2 + den) / (2 * den)
}

type Invoice struct {
	Tenant    string
	No        string
	Period    string
	Total     int64 // 含税金额（分）；红票为负
	Net       int64 // 不含税金额
	Tax       int64 // 税额
	RateBP    int64 // 税率基点：600 = 6%
	Due       time.Time
	DocStatus string // issued / red_flushed
	Paid      int64
}

func (inv *Invoice) status() string {
	if inv.Paid <= 0 {
		return "unpaid"
	}
	if inv.Paid < inv.Total {
		return "partially_paid"
	}
	return "paid"
}

type Engine struct {
	invoices     []*Invoice
	applied      map[string]bool // 已处理的回款回调
	unapplied    map[string]int64
	state        map[string]string // active / suspended
	dunningStage map[string]int
	seq          int
}

func newEngine() *Engine {
	return &Engine{
		applied: map[string]bool{}, unapplied: map[string]int64{},
		state: map[string]string{"t-001": "active", "t-002": "active", "t-003": "active",
			"t-004": "active", "t-005": "active"},
		dunningStage: map[string]int{},
	}
}

func (e *Engine) issue(tenant, period string, total, rateBP int64, due time.Time) *Invoice {
	e.seq++
	tax := taxOf(total, rateBP)
	inv := &Invoice{Tenant: tenant, No: fmt.Sprintf("FP-%s-%04d", period, e.seq),
		Period: period, Total: total, Net: total - tax, Tax: tax, RateBP: rateBP,
		Due: due, DocStatus: "issued"}
	e.invoices = append(e.invoices, inv)
	return inv
}

func (e *Engine) outstanding(tenant string) int64 {
	var out int64
	for _, inv := range e.invoices {
		if inv.Tenant == tenant && inv.DocStatus == "issued" && inv.Total > 0 {
			out += inv.Total - inv.Paid
		}
	}
	return out
}

// pay 把一笔回款按最早的未付蓝票顺序核销；同一 payment_id 重复回调只生效一次
func (e *Engine) pay(id, tenant string, amount int64, at time.Time) {
	if e.applied[id] {
		fmt.Printf("  %s 重复回调 %s %d 分 → 幂等忽略（已核销不变）\n", at.Format("01-02"), id, amount)
		return
	}
	e.applied[id] = true
	remaining := amount
	var applied int64
	for _, inv := range e.invoices {
		if inv.Tenant != tenant || inv.DocStatus != "issued" || inv.Total <= 0 {
			continue
		}
		out := inv.Total - inv.Paid
		if out <= 0 {
			continue
		}
		use := out
		if use > remaining {
			use = remaining
		}
		inv.Paid += use
		remaining -= use
		applied += use
		if remaining == 0 {
			break
		}
	}
	if remaining > 0 {
		e.unapplied[tenant] += remaining
	}
	fmt.Printf("  %s 回款 %s %s %d 分 → 核销 %d 分，未收 %d 分，预收 %d 分\n",
		at.Format("01-02"), id, tenant, amount, applied, e.outstanding(tenant), e.unapplied[tenant])
	if e.outstanding(tenant) == 0 && e.state[tenant] == "suspended" {
		e.state[tenant] = "active"
		fmt.Printf("       └ %s 欠款结清 → 租户状态 suspended → active（恢复服务）\n", tenant)
	}
}

var stages = []struct {
	days int
	name string
	act  string
}{
	{7, "第 1 级", "发送到期提醒"},
	{14, "第 2 级", "发送逾期警告并限制非关键功能"},
	{30, "第 3 级", "停服 suspended（只拒绝业务请求，数据保留）"},
	{60, "第 4 级", "转人工催收 / 坏账复核"},
}

func (e *Engine) runDunning(at time.Time) {
	tenants := make([]string, 0, len(e.state))
	for t := range e.state {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	for _, t := range tenants {
		var maxDays int
		for _, inv := range e.invoices {
			if inv.Tenant != t || inv.DocStatus != "issued" || inv.Total <= 0 || inv.Paid >= inv.Total {
				continue
			}
			d := int(at.Sub(inv.Due).Hours() / 24)
			if d > maxDays {
				maxDays = d
			}
		}
		if maxDays <= 0 {
			continue
		}
		stage := 0
		for i, s := range stages {
			if maxDays >= s.days {
				stage = i + 1
			}
		}
		if stage <= e.dunningStage[t] {
			if e.dunningStage[t] >= 3 {
				fmt.Printf("  %s %s 逾期 %d 天 → 已停服，不重复发送催收\n", at.Format("01-02"), t, maxDays)
			}
			continue
		}
		e.dunningStage[t] = stage
		if stage == 3 {
			e.state[t] = "suspended"
		}
		fmt.Printf("  %s %s 逾期 %d 天 → %s：%s\n", at.Format("01-02"), t, maxDays, stages[stage-1].name, stages[stage-1].act)
	}
}

func (e *Engine) redFlush(no string) {
	var orig *Invoice
	for _, inv := range e.invoices {
		if inv.No == no {
			orig = inv
		}
	}
	if orig == nil || orig.Total < 0 {
		fmt.Printf("  红冲 %s 失败：找不到原蓝票\n", no)
		return
	}
	if orig.DocStatus == "red_flushed" {
		fmt.Printf("  红冲 %s 被拒：原票已红冲，不能重复开红票\n", no)
		return
	}
	orig.DocStatus = "red_flushed"
	red := &Invoice{Tenant: orig.Tenant, No: orig.No + "-R", Period: orig.Period,
		Total: -orig.Total, Net: -orig.Net, Tax: -orig.Tax, RateBP: orig.RateBP,
		Due: orig.Due, DocStatus: "issued"}
	e.invoices = append(e.invoices, red)
	fmt.Printf("  红冲 %s → 红票 %s：总额 %d、不含税 %d、税额 %d；原票状态 issued → red_flushed\n",
		no, red.No, red.Total, red.Net, red.Tax)
}

func (e *Engine) netInvoiced(tenant string) int64 {
	var sum int64
	for _, inv := range e.invoices {
		if inv.Tenant == tenant {
			sum += inv.Total
		}
	}
	return sum
}

func main() {
	e := newEngine()
	// 收款与催收用同一批应收：t-001 350（账单 300 + 迟到调整单 50）、t-002 170、t-003 1200、t-004 500、t-005 800
	novDue := day(11, 15)
	e.issue("t-001", "2026-11", 350, 600, novDue)
	e.issue("t-002", "2026-11", 170, 600, novDue)
	e.issue("t-003", "2026-11", 1200, 600, novDue)
	e.issue("t-004", "2026-11", 500, 600, novDue)
	e.issue("t-005", "2026-10", 800, 600, day(10, 15))

	fmt.Println("== 收款核销：部分付款、多付转预收、重复回调幂等 ==")
	e.pay("p-1", "t-001", 350, day(11, 10))
	e.pay("p-1", "t-001", 350, day(11, 10))
	e.pay("p-2", "t-002", 100, day(11, 10))
	e.pay("p-4", "t-002", 70, day(11, 12))
	e.pay("p-3", "t-003", 1300, day(11, 10))
	fmt.Println("  发票状态：", func() string {
		s := ""
		for _, inv := range e.invoices {
			if inv.Total > 0 {
				s += fmt.Sprintf("%s=%s ", inv.Tenant, inv.status())
			}
		}
		return s
	}())

	fmt.Println("\n== 催收：按逾期天数分级，停服与续费恢复 ==")
	for _, d := range []time.Time{day(10, 22), day(10, 29), day(11, 14), day(11, 22), day(11, 29), day(12, 15), day(12, 16)} {
		e.runDunning(d)
	}
	fmt.Printf("  当前租户状态：t-004=%s t-005=%s\n", e.state["t-004"], e.state["t-005"])
	e.pay("p-5", "t-004", 500, day(12, 17))
	fmt.Printf("  当前租户状态：t-004=%s t-005=%s\n", e.state["t-004"], e.state["t-005"])

	fmt.Println("\n== 发票与税务：含税价价税分离、红冲、税率版本 ==")
	for _, inv := range e.invoices {
		if inv.Tenant == "t-001" || inv.Tenant == "t-002" || inv.Tenant == "t-004" || inv.Tenant == "t-005" {
			fmt.Printf("  %s %s 含税 %d = 不含税 %d + 税 %d（税率 %.2f%%）\n",
				inv.Tenant, inv.No, inv.Total, inv.Net, inv.Tax, float64(inv.RateBP)/100)
		}
	}
	e.redFlush("FP-2026-11-0001")
	e.redFlush("FP-2026-11-0001")
	e.issue("t-001", "2026-11", 350, 600, novDue)
	fmt.Printf("  t-001 开票净额 = %d 分（红票与原蓝票相抵）\n", e.netInvoiced("t-001"))
	jan := taxOf(350, 1300)
	fmt.Printf("  税率版本：2026 年 6%% → 2027-01 生效 13%%；同样 350 分含税：税 %d、不含税 %d\n", jan, 350-jan)
}
