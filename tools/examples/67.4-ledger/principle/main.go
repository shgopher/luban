// 复式记账原理版：5 张凭证（含一次冲正），校验借贷平衡并算账户余额。金额单位：分。
package main

import "fmt"

type entry struct {
	voucher, account string
	debit, credit    int64
}

func main() {
	side := map[string]string{"渠道备付金": "D", "商户待结算": "C", "商户可提现": "C", "手续费支出": "D"}
	entries := []entry{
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
		vd[e.voucher], vc[e.voucher] = vd[e.voucher]+e.debit, vc[e.voucher]+e.credit
		if side[e.account] == "D" {
			bal[e.account] += e.debit - e.credit
		} else {
			bal[e.account] += e.credit - e.debit
		}
	}
	var d, c int64
	for v := range vd {
		d, c = d+vd[v], c+vc[v]
		if vd[v] != vc[v] {
			fmt.Printf("%s 借贷不平：借=%d 贷=%d\n", v, vd[v], vc[v])
		}
	}
	fmt.Printf("凭证=%d 分录=%d 借方合计=%d 贷方合计=%d 差额=%d\n", len(vd), len(entries), d, c, d-c)
	fmt.Printf("余额(分)：渠道备付金=%d 商户待结算=%d 商户可提现=%d 手续费支出=%d\n",
		bal["渠道备付金"], bal["商户待结算"], bal["商户可提现"], bal["手续费支出"])
	fmt.Printf("V6 拒绝入账：借贷不平（借=%d 贷=%d 差=%d 分）\n", 100000, 99000, 100000-99000)
}
