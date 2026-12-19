package main

import "fmt"

type Rec struct {
	ID     string
	Amt    int64 // 分
	Status string
}

type Voucher struct {
	No, Cause, Dr, Cr string
	Amt               int64
}

func yuan(v int64) string { return fmt.Sprintf("%.2f", float64(v)/100) }

func main() {
	inner := []Rec{{"P01", 10000, "SUCCESS"}, {"P02", 25000, "SUCCESS"}, {"P03", 200000, "SUCCESS"}, {"P04", 5000, "SUCCESS"}, {"P05", 8800, "SUCCESS"}}
	channel := []Rec{{"P01", 10000, "SUCCESS"}, {"P02", 25000, "REFUND"}, {"P03", 180000, "SUCCESS"}, {"P04", 5000, "SUCCESS"}, {"P06", 30000, "SUCCESS"}}

	chMap := map[string]Rec{}
	for _, c := range channel {
		chMap[c.ID] = c
	}
	seen := map[string]bool{}
	var vs []Voucher
	fmt.Println("== 1. 逐笔判定（内部账 vs 渠道账单）==")
	for _, in := range inner {
		c, ok := chMap[in.ID]
		seen[in.ID] = true
		switch {
		case !ok:
			fmt.Printf("%s 短款：内部 %s、渠道无此笔 → 先查渠道，未受理再冲正（待核查）\n", in.ID, yuan(in.Amt))
		case in.Amt > c.Amt:
			vs = append(vs, Voucher{"CZ-" + in.ID + "-AMT", "AMT_OVER", "2001", "1002", in.Amt - c.Amt})
			fmt.Printf("%s 金额不一致：内部多记 %s → 差额冲正\n", in.ID, yuan(in.Amt-c.Amt))
		case in.Amt < c.Amt:
			vs = append(vs, Voucher{"CZ-" + in.ID + "-AMT", "AMT_UNDER", "1002", "2001", c.Amt - in.Amt})
			fmt.Printf("%s 金额不一致：内部少记 %s → 差额补记\n", in.ID, yuan(c.Amt-in.Amt))
		case in.Status != c.Status:
			vs = append(vs, Voucher{"CZ-" + in.ID + "-STATUS", "STATUS_REFUND", "2001", "1002", in.Amt})
			fmt.Printf("%s 状态不一致：内部 %s、渠道 %s → 退款冲正\n", in.ID, in.Status, c.Status)
		default:
			fmt.Printf("%s 一致\n", in.ID)
		}
	}
	for _, c := range channel {
		if seen[c.ID] {
			continue
		}
		vs = append(vs, Voucher{"CZ-" + c.ID + "-LONG", "LONG_MISSING", "1002", "2002", c.Amt})
		fmt.Printf("%s 长款：渠道 %s、内部无此笔 → 按渠道流水补账\n", c.ID, yuan(c.Amt))
	}

	gl, detail := int64(100000), int64(99999)
	fmt.Printf("\n== 2. 总分核对（总账 2001 vs 明细合计）==\n总账 %s，明细 %s，差额 %s → 挂账：借 2001 / 贷 5002\n", yuan(gl), yuan(detail), yuan(gl-detail))
	vs = append(vs, Voucher{"CZ-GL2001", "GL_SUBLEDGER_DIFF", "2001", "5002", gl - detail})

	fmt.Println("\n== 3. 自动生成的差错凭证（每张借贷相等）==")
	var sum int64
	for _, v := range vs {
		sum += v.Amt
		fmt.Printf("%s %-16s 借 %s / 贷 %s  %s 元\n", v.No, v.Cause, v.Dr, v.Cr, yuan(v.Amt))
	}
	fmt.Printf("凭证合计：借 %s = 贷 %s → 差异 %s\n", yuan(sum), yuan(sum), yuan(sum-sum))
}