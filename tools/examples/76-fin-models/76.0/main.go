// 第 76 章 金融核心架构 · 概论：四把尺子（账平、结算、差错、守成）。
// 只用 Go 标准库：输入写死在程序里，不读文件、不联网、不取系统时间。
// 数据与 76.1–76.5 各节示例同源，输出可逐格对账。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }

func main() {
	// ── 尺子一 · 账平：9 个科目、5 张平衡凭证 + 1 张故意写错的 ──
	type acct struct {
		kind         string
		open, dr, cr int64
	}
	accts := map[string]*acct{
		"1001": {"资产", 8000, 0, 0}, "1002": {"资产", 5000, 0, 0}, "1101": {"资产", 0, 0, 0},
		"2001": {"负债", 3000, 0, 0}, "2002": {"负债", 0, 0, 0}, "3001": {"权益", 10000, 0, 0},
		"3002": {"权益", 0, 0, 0}, "4001": {"收入", 0, 0, 0}, "5001": {"费用", 0, 0, 0},
	}
	type line struct {
		acct   string
		dr, cr int64
	}
	vs := []struct {
		id, biz string
		lines   []line
	}{
		{"V001", "PAY-001", []line{{"1001", 10000, 0}, {"2001", 0, 10000}}},
		{"V002", "PAY-002", []line{{"1101", 50000, 0}, {"2001", 0, 50000}}},
		{"V003", "PAY-003", []line{{"2001", 300, 0}, {"4001", 0, 300}}},
		{"V004", "PAY-004", []line{{"5001", 120, 0}, {"2002", 0, 120}}},
		{"V005", "PAY-005", []line{{"1002", 2000, 0}, {"1001", 0, 2000}}},
		{"V006", "BAD-006", []line{{"1001", 500, 0}, {"2001", 0, 400}}},
	}
	accepted, rejected := 0, 0
	for _, v := range vs {
		var d, c int64
		for _, l := range v.lines {
			d, c = d+l.dr, c+l.cr
		}
		if d != c { // 借贷不平：整张拒绝，一分钱都不进账
			fmt.Printf("尺子一 账平：%s 借 %d ≠ 贷 %d（差 %d）→ 拒收；", v.id, d, c, d-c)
			rejected++
			continue
		}
		for _, l := range v.lines {
			accts[l.acct].dr, accts[l.acct].cr = accts[l.acct].dr+l.dr, accts[l.acct].cr+l.cr
		}
		accepted++
	}
	var debit, credit, assets, liab, equity, income, expense int64
	for _, a := range accts {
		b := a.open + a.dr - a.cr // 资产/费用借增；其余贷增
		if a.kind != "资产" && a.kind != "费用" {
			b = a.open + a.cr - a.dr
		}
		if a.kind == "资产" || a.kind == "费用" {
			debit += b
		} else {
			credit += b
		}
		switch a.kind {
		case "资产":
			assets += b
		case "费用":
			expense += b
		case "收入":
			income += b
		case "负债":
			liab += b
		case "权益":
			equity += b
		}
	}
	glBal := accts["2001"].open + accts["2001"].cr - accts["2001"].dr
	fmt.Printf("接受 %d 张、拒绝 %d 张；试算平衡 借 %d 对 贷 %d 差 %d；", accepted, rejected, debit, credit, debit-credit)
	fmt.Printf("恒等式 资产 %d = 负债 %d + 权益 %d +（收入 %d − 费用 %d）；", assets, liab, equity, income, expense)
	fmt.Printf("偷改 2001 余额 +100 → 总分核对 %d 对 %d 差 %d\n", glBal, glBal+100, glBal-(glBal+100))

	// ── 尺子二 · 结算：10 笔交易、万六手续费，多边轧差后看谁头寸不足 ──
	type txn struct {
		payer, payee string
		amt          int64
	}
	fee := func(c int64) int64 { return (c*6 + 5000) / 10000 } // 万六，四舍五入到分
	ts := []txn{{"A", "B", 12345}, {"B", "C", 80000}, {"C", "A", 250000}, {"D", "A", 66666}, {"A", "D", 999},
		{"B", "A", 1500000}, {"C", "D", 43210}, {"D", "B", 70000}, {"A", "C", 550000}, {"B", "D", 100}}
	net := map[string]int64{"A": 0, "B": 0, "C": 0, "D": 0, "CC": 0}
	pos := map[string]int64{"A": 800000, "B": 300000, "C": 2000000, "D": 100000}
	var amtTotal, feeTotal, payerSum int64
	for _, t := range ts {
		f := fee(t.amt)
		amtTotal, feeTotal = amtTotal+t.amt, feeTotal+f
		net[t.payer] -= t.amt + f // 付款方付本金 + 手续费
		net[t.payee] += t.amt     // 收款方只收本金
		net["CC"] += f            // 清算机构收手续费
	}
	fmt.Print("尺子二 结算：")
	for _, m := range []string{"A", "B", "C", "D", "CC"} {
		fmt.Printf("%s %s ", m, yuan(net[m]))
	}
	fmt.Printf("Σ %s；", yuan(net["A"]+net["B"]+net["C"]+net["D"]+net["CC"]))
	instructions := 0
	for _, m := range []string{"A", "B", "C", "D"} {
		if net[m] < 0 {
			payerSum += -net[m]
			instructions++
			state := "足额"
			if pos[m] < -net[m] {
				state = "头寸不足排队"
			}
			fmt.Printf("%s 需付 %s 头寸 %s %s；", m, yuan(-net[m]), yuan(pos[m]), state)
		} else if net[m] > 0 {
			instructions++
		}
	}
	fmt.Printf("逐笔全额 %d 笔 %s → 多边净额 %d 笔划拨 %s\n", len(ts), yuan(amtTotal+feeTotal), instructions, yuan(payerSum))

	// ── 尺子三 · 差错：平台 5 笔对渠道 5 笔，逐笔判定后生成差错凭证 ──
	type rec struct {
		id, status string
		amt        int64
	}
	platform := []rec{{"P01", "SUCCESS", 10000}, {"P02", "SUCCESS", 25000}, {"P03", "SUCCESS", 200000}, {"P04", "SUCCESS", 5000}, {"P05", "SUCCESS", 8800}}
	channel := []rec{{"P01", "SUCCESS", 10000}, {"P02", "REFUND", 25000}, {"P03", "SUCCESS", 180000}, {"P04", "SUCCESS", 5000}, {"P06", "SUCCESS", 30000}}
	var platSum, chanSum, voucherSum int64
	ch := map[string]rec{}
	seen := map[string]bool{}
	for _, c := range channel {
		ch[c.id], chanSum = c, chanSum+c.amt
	}
	fmt.Print("尺子三 差错：")
	for _, p := range platform {
		platSum += p.amt
		c, ok := ch[p.id]
		seen[p.id] = true
		switch {
		case !ok:
			fmt.Printf("%s 短款 %s 待核查（不动账）；", p.id, yuan(p.amt))
		case c.status != p.status:
			fmt.Printf("%s 状态不一致 冲正 %s（STATUS_REFUND）；", p.id, yuan(p.amt))
			voucherSum += p.amt
		case c.amt != p.amt:
			fmt.Printf("%s 多记 冲正 %s（AMT_OVER）；", p.id, yuan(p.amt-c.amt))
			voucherSum += p.amt - c.amt
		}
	}
	for _, c := range channel {
		if !seen[c.id] {
			fmt.Printf("%s 长款 补账 %s（LONG_MISSING）；", c.id, yuan(c.amt))
			voucherSum += c.amt
		}
	}
	voucherSum++ // 总账 2001 为 1000.00、明细 999.99，差 0.01 元挂账（借 2001 / 贷 5002）
	fmt.Printf("平台 %s 对渠道 %s 差 %s = 300.00−200.00−88.00；凭证合计 %s（含挂账 0.01）\n", yuan(platSum), yuan(chanSum), yuan(chanSum-platSum), yuan(voucherSum))

	// ── 尺子四 · 守成：限额并发、重试、RTO / RPO / 回切、审计哈希链 ──
	const limit, each, n = int64(200000), int64(45000), 10
	fmt.Printf("尺子四 守成：%d 并发×%d、限额 %d → 非原子放行 %d 笔承诺 %d、计数器 %d、超 %d；原子通过 %d 笔 %d、拒 %d 笔；",
		n, each, limit, n, each*n, each, each*n-limit, limit/each, (limit/each)*each, n-limit/each)
	fmt.Printf("重试 45000→90000（无幂等）/ 停在 45000（带幂等）；")
	rto := 0
	for _, s := range []int{15, 60, 30, 20, 90, 150} {
		rto += s
	}
	fmt.Printf("RTO 15+60+30+20+90+150 = %d 秒 ≈ %.1f 分钟；RPO 2.0 秒×1200 笔/秒 = %d 笔；回切 300+180+120 = %d 秒（≥ 10 分钟）；",
		rto, float64(rto)/60, int(2.0*1200), 300+180+120)

	type audit struct {
		seq                   int
		actor, action, detail string
		prev, hash            string
	}
	digest := func(prev, actor, action, detail string) string {
		h := sha256.Sum256([]byte(prev + "|" + actor + "|" + action + "|" + detail))
		return hex.EncodeToString(h[:])
	}
	zero := "0000000000000000000000000000000000000000000000000000000000000000"
	ops := []audit{
		{seq: 1, actor: "ops-li", action: "开户", detail: "客户 C9001 开立 I 类户，证件已核验"},
		{seq: 2, actor: "ops-li", action: "限额变更", detail: "C9001 单笔限额 50000→20000，附审批单 SP-771"},
		{seq: 3, actor: "ops-wang", action: "手工调账", detail: "内部户 2002 转入 1000 元，双人复核：ops-zhao"},
		{seq: 4, actor: "ops-zhao", action: "复核", detail: "同意调账凭证 CZ-012，核对原始流水 P03"},
		{seq: 5, actor: "ops-li", action: "导出", detail: "导出 T 日流水 1200 条，用途：监管报送"},
	}
	prev := zero
	for i := range ops {
		ops[i].prev, ops[i].hash = prev, digest(prev, ops[i].actor, ops[i].action, ops[i].detail)
		prev = ops[i].hash
	}
	chainOK := true
	prev = zero
	for _, o := range ops {
		if o.prev != prev || o.hash != digest(o.prev, o.actor, o.action, o.detail) {
			chainOK = false
			break
		}
		prev = o.hash
	}
	ops[2].detail = "内部户 2002 转入 10000 元，双人复核：ops-zhao" // 篡改第 3 条
	bad := 0
	prev = zero
	for _, o := range ops {
		if o.prev != prev || o.hash != digest(o.prev, o.actor, o.action, o.detail) {
			bad = o.seq
			break
		}
		prev = o.hash
	}
	fmt.Printf("审计链 5 条建链有效=%v；篡改 seq=3 → 校验失败于 seq=%d\n", chainOK, bad)
}
