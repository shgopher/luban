// 74.9 合约、品牌与保量广告 · 原理版（纯 Go 标准库）
// 只演示保量合约的履约核算：排期日目标、品牌安全拦截、缺口阶梯赔付、
// 补量（makegood）抵扣、赔付单幂等与撤销。生产版把这些落在 PostgreSQL 16。
package main

import (
	"fmt"
	"math"
	"sort"
)

type Contract struct {
	ID          string
	StartDay    int // 第 1 天 = 合约首日
	Days        int
	TotalTarget int
	DailyTarget int
	CPMCents    int // 每千次曝光价格（分）
}

type Delivery struct {
	Day       int
	Delivered int
	Blocked   bool
	Rule      string
}

type Makegood struct {
	Day         int
	Impressions int
	Note        string
}

type Comp struct {
	ID        int
	Contract  string
	Shortfall int
	Pct       float64
	Mult      float64
	Amount    int // 分
	State     string
	Note      string
}

type Calc struct {
	Total        int
	Makegood     int
	Shortfall    int
	Pct          float64
	Mult         float64
	Amount       int
	NeedCompense bool
}

var rules = map[string]string{
	"B01": "竞品相邻内容",
	"B02": "负面舆情内容",
	"B03": "违禁品类内容",
}

type Ledger struct {
	contracts map[string]*Contract
	deliv     map[string]map[int]Delivery
	makegoods map[string][]Makegood
	comps     []*Comp
	nextID    int
}

func NewLedger() *Ledger {
	return &Ledger{
		contracts: map[string]*Contract{},
		deliv:     map[string]map[int]Delivery{},
		makegoods: map[string][]Makegood{},
		nextID:    1,
	}
}

func (l *Ledger) AddContract(c *Contract) {
	l.contracts[c.ID] = c
	l.deliv[c.ID] = map[int]Delivery{}
}

func (l *Ledger) SetDelivery(cid string, day, delivered int, blocked bool, rule string) error {
	c, ok := l.contracts[cid]
	if !ok {
		return fmt.Errorf("合约不存在: %s", cid)
	}
	if day < c.StartDay || day >= c.StartDay+c.Days {
		return fmt.Errorf("投放日 %d 不在合约排期 %d..%d 内", day, c.StartDay, c.StartDay+c.Days-1)
	}
	if delivered < 0 || delivered > c.DailyTarget {
		return fmt.Errorf("单日履约 %d 超出日目标 0..%d，多投需走加量审批", delivered, c.DailyTarget)
	}
	if blocked {
		if _, ok := rules[rule]; !ok {
			return fmt.Errorf("品牌安全规则未登记: %s", rule)
		}
	}
	l.deliv[cid][day] = Delivery{Day: day, Delivered: delivered, Blocked: blocked, Rule: rule}
	return nil
}

func (l *Ledger) GrantMakegood(cid string, day, impressions int, note string) error {
	if _, ok := l.contracts[cid]; !ok {
		return fmt.Errorf("合约不存在: %s", cid)
	}
	if impressions <= 0 {
		return fmt.Errorf("补量曝光必须为正数")
	}
	l.makegoods[cid] = append(l.makegoods[cid], Makegood{Day: day, Impressions: impressions, Note: note})
	return nil
}

func (l *Ledger) CalcShortfall(cid string) Calc {
	c := l.contracts[cid]
	total := 0
	for _, d := range l.deliv[cid] {
		total += d.Delivered
	}
	mg := 0
	for _, m := range l.makegoods[cid] {
		mg += m.Impressions
	}
	short := c.TotalTarget - total - mg
	if short < 0 {
		short = 0
	}
	pct := math.Round(float64(short)*10000/float64(c.TotalTarget)) / 100
	mult := 0.0
	switch {
	case pct <= 1:
		mult = 0
	case pct <= 5:
		mult = 1.0
	default:
		mult = 1.5
	}
	amount := 0
	if short > 0 && mult > 0 {
		raw := float64(short) * float64(c.CPMCents) / 1000 * mult
		amount = int(math.Round(raw))
	}
	return Calc{Total: total, Makegood: mg, Shortfall: short, Pct: pct, Mult: mult, Amount: amount, NeedCompense: amount > 0}
}

func (l *Ledger) IssueCompensation(cid, note string) (*Comp, error) {
	if _, ok := l.contracts[cid]; !ok {
		return nil, fmt.Errorf("合约不存在: %s", cid)
	}
	for _, cp := range l.comps {
		if cp.Contract == cid && cp.State == "issued" {
			return nil, fmt.Errorf("合约 %s 已存在有效赔付单 #%d，禁止重复计赔", cid, cp.ID)
		}
	}
	calc := l.CalcShortfall(cid)
	if !calc.NeedCompense {
		return nil, fmt.Errorf("无需赔付: 缺口 %.2f%%（赔付倍率 %.1f），缺口 %d 曝光", calc.Pct, calc.Mult, calc.Shortfall)
	}
	cp := &Comp{ID: l.nextID, Contract: cid, Shortfall: calc.Shortfall, Pct: calc.Pct, Mult: calc.Mult, Amount: calc.Amount, State: "issued", Note: note}
	l.nextID++
	l.comps = append(l.comps, cp)
	return cp, nil
}

func (l *Ledger) VoidCompensation(id int, reason string) error {
	for _, cp := range l.comps {
		if cp.ID != id {
			continue
		}
		if cp.State != "issued" {
			return fmt.Errorf("赔付单 #%d 当前 %s，不能撤销", id, cp.State)
		}
		cp.State = "void"
		cp.Note += " | 撤销: " + reason
		return nil
	}
	return fmt.Errorf("赔付单不存在: %d", id)
}

func main() {
	fmt.Println("=== 74.9 保量合约：履约、品牌安全、阶梯赔付与补量 ===")
	l := NewLedger()
	l.AddContract(&Contract{ID: "GD-1", StartDay: 1, Days: 30, TotalTarget: 3000000, DailyTarget: 100000, CPMCents: 2000})
	l.AddContract(&Contract{ID: "GD-2", StartDay: 1, Days: 7, TotalTarget: 490000, DailyTarget: 70000, CPMCents: 3000})
	fmt.Println("合约 GD-1：30 天 300 万曝光，日目标 10 万，CPM 20 元（2000 分）")
	fmt.Println("合约 GD-2：7 天 49 万曝光，日目标 7 万，CPM 30 元（3000 分）")

	fmt.Println("\n1. GD-1 履约：1-5 天各 10 万；6-8 天品牌安全拦截只投 6 万；9-30 天各 10 万")
	for d := 1; d <= 30; d++ {
		switch {
		case d >= 6 && d <= 8:
			l.SetDelivery("GD-1", d, 60000, true, "B02")
		default:
			l.SetDelivery("GD-1", d, 100000, false, "")
		}
	}
	calc := l.CalcShortfall("GD-1")
	fmt.Printf("  已投 %d / 目标 3000000，缺口 %d（%.2f%%），倍率 %.1f，应赔 %d 分（%.2f 元）\n",
		calc.Total, calc.Shortfall, calc.Pct, calc.Mult, calc.Amount, float64(calc.Amount)/100)

	fmt.Println("\n2. 失败路径：越界投放日、超日目标、未登记品牌安全规则")
	if err := l.SetDelivery("GD-1", 31, 100000, false, ""); err != nil {
		fmt.Println("  越界日被拒:", err)
	}
	if err := l.SetDelivery("GD-1", 1, 120000, false, ""); err != nil {
		fmt.Println("  超日目标被拒:", err)
	}
	if err := l.SetDelivery("GD-1", 29, 60000, true, "B99"); err != nil {
		fmt.Println("  未登记规则被拒:", err)
	}
	// 越界和超目标的调用不会写入，但第 30 天原值仍在；重新确认未污染
	calc = l.CalcShortfall("GD-1")
	fmt.Printf("  三次失败调用后 GD-1 已投仍为 %d，缺口 %d\n", calc.Total, calc.Shortfall)

	fmt.Println("\n3. 计赔：4% 缺口落在 1%-5% 档（×1.0）→ 240000 分（2400 元）")
	cp, err := l.IssueCompensation("GD-1", "品牌安全拦截 3 天导致缺口")
	if err != nil {
		fmt.Println("  计赔失败:", err)
	} else {
		fmt.Printf("  赔付单 #%d：缺口 %d 曝光（%.2f%%）×%.1f → %d 分 state=%s\n", cp.ID, cp.Shortfall, cp.Pct, cp.Mult, cp.Amount, cp.State)
	}

	fmt.Println("\n4. 失败路径：同一合约重复计赔被幂等拦截")
	if _, err := l.IssueCompensation("GD-1", "重复提交"); err != nil {
		fmt.Println("  重复计赔被拒:", err)
	}

	fmt.Println("\n5. 可退：撤销赔付单 #1 改走补量，补量 2 天×10 万后缺口归零")
	if err := l.VoidCompensation(1, "客户选择补量"); err != nil {
		fmt.Println("  撤销失败:", err)
	} else {
		fmt.Println("  赔付单 #1 已置 void")
	}
	if err := l.VoidCompensation(1, "二次撤销"); err != nil {
		fmt.Println("  重复撤销被拒:", err)
	}
	l.GrantMakegood("GD-1", 31, 100000, "补量第 1 天")
	l.GrantMakegood("GD-1", 32, 100000, "补量第 2 天")
	calc = l.CalcShortfall("GD-1")
	fmt.Printf("  GD-1 已投 %d + 补量 %d = %d，缺口 %d（%.2f%%），应赔 %d 分\n",
		calc.Total, calc.Makegood, calc.Total+calc.Makegood, calc.Shortfall, calc.Pct, calc.Amount)
	if _, err := l.IssueCompensation("GD-1", "补量后复核"); err != nil {
		fmt.Println("  补量后计赔:", err)
	}

	fmt.Println("\n6. GD-2 大缺口：7 天每天只投 3.5 万，缺口 50% 走 >5% 档（×1.5）")
	for d := 1; d <= 7; d++ {
		l.SetDelivery("GD-2", d, 35000, false, "")
	}
	calc = l.CalcShortfall("GD-2")
	cp2, err := l.IssueCompensation("GD-2", "连续低量投放")
	if err != nil {
		fmt.Println("  计赔失败:", err)
	} else {
		fmt.Printf("  缺口 %d（%.2f%%）×%.1f → 赔付单 #%d 金额 %d 分（%.2f 元）\n",
			calc.Shortfall, calc.Pct, calc.Mult, cp2.ID, cp2.Amount, float64(cp2.Amount)/100)
	}

	fmt.Println("\n=== 最终状态 ===")
	var ids []string
	for id := range l.contracts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := l.CalcShortfall(id)
		fmt.Printf("  %s 履约 %d / 目标 %d，缺口 %d（%.2f%%），应赔 %d 分\n",
			id, c.Total+c.Makegood, l.contracts[id].TotalTarget, c.Shortfall, c.Pct, c.Amount)
	}
	for _, c := range l.comps {
		fmt.Printf("  赔付单 #%d %s %d 分 state=%s note=%s\n", c.ID, c.Contract, c.Amount, c.State, c.Note)
	}
}
