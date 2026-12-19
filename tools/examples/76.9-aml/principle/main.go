package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// 演示口径：金额单位是分；大额阈值 50000.00 元；分拆规则：单笔落在阈值 90%~100% 之间、
// 笔数 ≥3、当日累计 ≥ 阈值；名称相似度用二元组 Dice 系数（1.000 = 完全相同），精确命中制裁名单阻断，
// 精确命中 PEP 或相似度 ≥0.80 转人工复核。日期全部是固定输入，不读系统时钟。
const (
	largeThreshold  = int64(5_000_000) // 50000.00 元
	splitBandLow    = int64(4_500_000) // 阈值的 90%
	splitMinCount   = 3
	reviewThreshold = 0.80
	amountLayout    = "2006-01-02"
)

type watchEntry struct {
	id, name, listType string // SANCTION / PEP
}

type txn struct {
	no, cust, payee string
	amount          int64
	date            string
	status          string // POSTED / BLOCKED / PENDING_REVIEW / REJECTED
}

type amlCase struct {
	no, cust, rule, date string
	status               string // DRAFT / CONFIRMED / FILED / DISMISSED
}

type report struct {
	no, kind, ref, cust, date string
}

type aml struct {
	listVer  string
	watch    []watchEntry
	txns     map[string]*txn
	cases    map[string]*amlCase
	reports  []report
	reportOf map[string]string // kind|ref -> report no
	events   []string
	caseSeq  int
	repSeq   int
}

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }

// normalize：转小写，只保留字母和数字，去掉空格、标点、连字符
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bigrams：相邻两个字符组成一个二元组；单字符时返回它自身。用集合（去重）避免长名字重复二元组放大。
func bigrams(s string) map[string]bool {
	rs := []rune(normalize(s))
	out := map[string]bool{}
	if len(rs) == 1 {
		out[string(rs)] = true
	}
	for i := 0; i+1 < len(rs); i++ {
		out[string(rs[i:i+2])] = true
	}
	return out
}

// similarity：Dice 系数 = 2 × 交集大小 / (A 的大小 + B 的大小)
func similarity(a, b string) float64 {
	ba, bb := bigrams(a), bigrams(b)
	if len(ba) == 0 || len(bb) == 0 {
		return 0
	}
	inter := 0
	for k := range ba {
		if bb[k] {
			inter++
		}
	}
	return float64(2*inter) / float64(len(ba)+len(bb))
}

type decision struct {
	verdict, entry string
	score          float64
}

func (a *aml) screen(name string) decision {
	n := normalize(name)
	best := decision{verdict: "PASS", score: 0}
	for _, e := range a.watch {
		if normalize(e.name) == n { // 归一化后完全相同
			if e.listType == "SANCTION" {
				return decision{verdict: "BLOCK", entry: e.id, score: 1}
			}
			return decision{verdict: "REVIEW", entry: e.id, score: 1}
		}
	}
	for _, e := range a.watch {
		if e.listType != "SANCTION" {
			continue
		}
		s := similarity(name, e.name)
		if s > best.score {
			best = decision{verdict: "PASS", entry: e.id, score: s}
		}
	}
	if best.score >= reviewThreshold {
		best.verdict = "REVIEW"
	}
	return best
}

func (a *aml) submit(no, cust, payee string, amount int64, date string) string {
	if _, ok := a.txns[no]; ok {
		return fmt.Sprintf("submit %s 幂等：交易已受理（%s）", no, a.txns[no].status)
	}
	d := a.screen(payee)
	t := &txn{no: no, cust: cust, payee: payee, amount: amount, date: date}
	switch d.verdict {
	case "BLOCK":
		t.status = "BLOCKED"
		a.txns[no] = t
		a.events = append(a.events, fmt.Sprintf("screen %s BLOCK entry=%s", no, d.entry))
		return fmt.Sprintf("submit %s 命中制裁名单 %s（相似度 %.3f）→ BLOCKED，不入账、不生成大额报告", no, d.entry, d.score)
	case "REVIEW":
		t.status = "PENDING_REVIEW"
		a.txns[no] = t
		a.events = append(a.events, fmt.Sprintf("screen %s REVIEW entry=%s score=%.3f", no, d.entry, d.score))
		return fmt.Sprintf("submit %s 筛查 REVIEW（%s 相似度 %.3f）→ PENDING_REVIEW，转人工复核，暂不入账", no, d.entry, d.score)
	}
	t.status = "POSTED"
	a.txns[no] = t
	a.events = append(a.events, fmt.Sprintf("screen %s PASS posted", no))
	return a.afterPost(t)
}

func (a *aml) approve(no string) string {
	t := a.txns[no]
	if t.status != "PENDING_REVIEW" {
		return fmt.Sprintf("approve %s 拒绝：当前状态 %s，不是 PENDING_REVIEW", no, t.status)
	}
	t.status = "POSTED"
	a.events = append(a.events, fmt.Sprintf("review %s approved posted", no))
	return a.afterPost(t)
}

// afterPost：入账后检查大额（当日累计）与分拆（笔数/金额带）
func (a *aml) afterPost(t *txn) string {
	msg := fmt.Sprintf("submit %s 筛查 PASS → POSTED %s（%s→%s，%s）", t.no, yuan(t.amount), t.cust, t.payee, t.date)
	var total int64
	bandCnt := 0
	for _, x := range a.txns {
		if x.cust == t.cust && x.date == t.date && x.status == "POSTED" {
			total += x.amount
			if x.amount >= splitBandLow && x.amount < largeThreshold {
				bandCnt++
			}
		}
	}
	if total >= largeThreshold {
		msg += "；" + a.fileLarge(t.cust, t.date)
	}
	if bandCnt >= splitMinCount && total >= largeThreshold {
		msg += "；" + a.openCase(t.cust, "SPLIT_THRESHOLD", t.date)
	}
	return msg
}

func (a *aml) fileLarge(cust, date string) string {
	key := "LTR|" + cust + "|" + date
	if no, ok := a.reportOf[key]; ok {
		return fmt.Sprintf("大额报告幂等：%s 当日累计 ≥ %s 已报 %s", cust, yuan(largeThreshold), no)
	}
	a.repSeq++
	no := fmt.Sprintf("LTR-%04d", a.repSeq)
	a.reportOf[key] = no
	a.reports = append(a.reports, report{no: no, kind: "LTR", ref: cust + "|" + date, cust: cust, date: date})
	a.events = append(a.events, fmt.Sprintf("report %s LTR cust=%s date=%s", no, cust, date))
	return fmt.Sprintf("生成大额报告 %s（%s 当日累计 ≥ %s）", no, cust, yuan(largeThreshold))
}

func (a *aml) openCase(cust, rule, date string) string {
	for _, c := range a.cases {
		if c.cust == cust && c.rule == rule && c.date == date {
			return fmt.Sprintf("可疑案例已存在 %s（%s，状态 %s）", c.no, rule, c.status)
		}
	}
	a.caseSeq++
	no := fmt.Sprintf("CASE-%04d", a.caseSeq)
	a.cases[no] = &amlCase{no: no, cust: cust, rule: rule, date: date, status: "DRAFT"}
	a.events = append(a.events, fmt.Sprintf("case %s %s cust=%s date=%s", no, rule, cust, date))
	return fmt.Sprintf("触发分拆规则 %s → 可疑案例 %s DRAFT（待人工复核）", rule, no)
}

func (a *aml) confirm(no, officer string) string {
	c := a.cases[no]
	if c == nil || c.status != "DRAFT" {
		return fmt.Sprintf("confirm %s 拒绝：只有 DRAFT 能确认", no)
	}
	c.status = "CONFIRMED"
	a.events = append(a.events, fmt.Sprintf("confirm %s officer=%s", no, officer))
	return fmt.Sprintf("confirm %s DRAFT → CONFIRMED（复核人 %s）", no, officer)
}

func (a *aml) fileSTR(no string) string {
	c := a.cases[no]
	key := "STR|" + no
	if r, ok := a.reportOf[key]; ok {
		return fmt.Sprintf("file_str %s 幂等：已报送 %s", no, r)
	}
	if c == nil || c.status != "CONFIRMED" {
		return fmt.Sprintf("file_str %s 拒绝：状态 %s，未经人工复核确认不能报送", no, c.status)
	}
	a.repSeq++
	r := fmt.Sprintf("STR-%04d", a.repSeq)
	a.reportOf[key] = r
	a.reports = append(a.reports, report{no: r, kind: "STR", ref: no, cust: c.cust, date: c.date})
	c.status = "FILED"
	a.events = append(a.events, fmt.Sprintf("file %s STR case=%s", r, no))
	return fmt.Sprintf("file_str %s CONFIRMED → FILED，生成可疑交易报告 %s（不得告知客户）", no, r)
}

func main() {
	a := &aml{
		listVer:  "WL-2026-12-18",
		watch:    []watchEntry{{"SAN-001", "ZHANG WEI", "SANCTION"}, {"SAN-002", "MOHAMMED ALI", "SANCTION"}, {"PEP-001", "LI NA", "PEP"}},
		txns:     map[string]*txn{},
		cases:    map[string]*amlCase{},
		reportOf: map[string]string{},
	}

	fmt.Println("== 1) 名单筛查（版本 " + a.listVer + "）==")
	for _, n := range []string{"Zhang Wei", "Mohamed Ali", "Wei Zhang", "Li Na", "Wang Fang"} {
		d := a.screen(n)
		fmt.Printf("  筛查 %-12s → %-6s 命中=%s 相似度=%.3f\n", n, d.verdict, d.entry, d.score)
	}

	fmt.Println("== 2) 交易监测：阻断、人工复核、大额报告、分拆案例 ==")
	fmt.Println(a.submit("T-001", "C003", "Zhang Wei", 1_000_000, "2026-12-18"))
	fmt.Println(a.submit("T-002", "C002", "Mohamed Ali", 6_000_000, "2026-12-18"))
	fmt.Println("  C002 复核前已入账金额合计 0.00（PENDING_REVIEW 不计入大额累计）")
	fmt.Println(a.approve("T-002"))
	for _, no := range []string{"T-003", "T-004", "T-005", "T-006", "T-007"} {
		fmt.Println(a.submit(no, "C001", "Wang Fang", 4_900_000, "2026-12-18"))
	}

	fmt.Println("== 3) 可疑报告：人工确认后才能报送，重报幂等 ==")
	fmt.Println(a.fileSTR("CASE-0001"))
	fmt.Println(a.confirm("CASE-0001", "合规官C-01"))
	fmt.Println(a.fileSTR("CASE-0001"))
	fmt.Println(a.fileSTR("CASE-0001"))

	fmt.Println("== 4) 统计 ==")
	stat := map[string]int{}
	for _, t := range a.txns {
		stat[t.status]++
	}
	keys := make([]string, 0, len(stat))
	for k := range stat {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Print("  交易状态：")
	for _, k := range keys {
		fmt.Printf("%s=%d ", k, stat[k])
	}
	fmt.Println()
	fmt.Printf("  报告：LTR=%d STR=%d，案例状态：CASE-0001=%s，事件 %d 条\n",
		countKind(a.reports, "LTR"), countKind(a.reports, "STR"), a.cases["CASE-0001"].status, len(a.events))
}

func countKind(rs []report, kind string) int {
	n := 0
	for _, r := range rs {
		if r.kind == kind {
			n++
		}
	}
	return n
}
