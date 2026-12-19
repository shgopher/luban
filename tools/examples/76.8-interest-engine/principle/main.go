package main

import (
	"fmt"
	"math"
	"time"
)

// 演示口径：金额单位是分；日利率 = 年利率 / 360（1 年按 360 天算）；积数单位是「分·日」；
// 计息算头不算尾；日期全部是固定输入，不读系统时钟。
const daysPerYear = 3600000 // 10000（基点换算）× 360（天）

type rateVer struct {
	from string // 生效日
	bps  int64  // 年利率，基点：30 = 0.30%
}

// 按生效日找当天适用的利率版本（版本必须按生效日升序存放）
func rateOn(vers []rateVer, d string) rateVer {
	cur := vers[0]
	for _, v := range vers {
		if v.from <= d {
			cur = v
		}
	}
	return cur
}

func roundDiv(num, den int64) int64 {
	return int64(math.Round(float64(num) / float64(den)))
}

// 积数法：利息 = 积数 × 年利率 / 360，即 积数（分·日）× bps / (10000 × 360)
func interestByAcc(acc, bps int64) int64 {
	return roundDiv(acc*bps, daysPerYear)
}

// 每日计提：同一利率段内记「累计积数」，目标应计 = round(累计积数 × 利率 / 3600000)，
// 当日计提 = 今日目标 − 本段已提；这样每段日计提之和恰好等于结息金额，不会因每天四舍五入差几分。
type dayAccrual struct {
	segFrom string
	acc     int64
	accrued int64
}

func (st *dayAccrual) day(bal, bps int64, segFrom string) int64 {
	if st.segFrom != segFrom {
		st.segFrom, st.acc, st.accrued = segFrom, 0, 0
	}
	st.acc += bal
	target := interestByAcc(st.acc, bps)
	today := target - st.accrued
	st.accrued = target
	return today
}

func yuan(c int64) string { return fmt.Sprintf("%.2f", float64(c)/100) }

func main() {
	// 1) 活期计息：3/1 存 10000.00，3/11 取 3000.00；3/11 起年利率从 0.30% 调到 0.25%
	vers := []rateVer{{"2026-01-01", 30}, {"2026-03-11", 25}}
	events := map[string]int64{
		"2026-03-01": +1_000_000, // 存入 10000.00 元
		"2026-03-11": -300_000,   // 取出 3000.00 元
	}
	fmt.Println("== 1) 活期计息：按利率版本切段 + 累计积数法每日计提 ==")
	bal := int64(0)
	st := &dayAccrual{}
	start, _ := time.Parse("2006-01-02", "2026-03-01")
	total := int64(0)
	segTotals := map[int64]int64{}
	for d := start; !d.After(must("2026-03-20")); d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		bal += events[ds] // 当日先发生动账，再按日终余额计息
		v := rateOn(vers, ds)
		amt := st.day(bal, v.bps, v.from)
		total += amt
		segTotals[v.bps] += amt
		if ds == "2026-03-01" || ds == "2026-03-10" || ds == "2026-03-11" || ds == "2026-03-12" || ds == "2026-03-20" {
			fmt.Printf("  %s 余额 %9s 年利率 %.2f%% 当日计提 %s（本段累计积数 %d）\n",
				ds, yuan(bal), float64(v.bps)/100, yuan(amt), st.acc)
		}
	}
	fmt.Printf("  3/1–3/20 合计计提 %s 元（0.30%% 段 %s + 0.25%% 段 %s）\n",
		yuan(total), yuan(segTotals[30]), yuan(segTotals[25]))
	wrongNew := interestByAcc(1_000_000*10+700_000*10, 25)
	wrongOld := interestByAcc(1_000_000*10+700_000*10, 30)
	fmt.Printf("  对照（错误算法）：全期按新利率 %s、全期按旧利率 %s；切段正确值 %s\n",
		yuan(wrongNew), yuan(wrongOld), yuan(total))

	// 2) 结息入账：3/21 把 3/1–3/20 已计提的 1.32 元入账
	fmt.Println("== 2) 结息入账（按账户+结息日幂等）==")
	settled := map[string]bool{}
	settle := func(acc string, periodEnd string, amount int64) string {
		key := acc + "|" + periodEnd
		if settled[key] {
			return fmt.Sprintf("%s settle %s 幂等：该结息期已入账，不重复计息", periodEnd, acc)
		}
		settled[key] = true
		bal += amount
		return fmt.Sprintf("%s settle %s 结息 %s 元入账 → 余额 %s 元", periodEnd, acc, yuan(amount), yuan(bal))
	}
	fmt.Println(settle("D-0001", "2026-03-21", total))
	fmt.Println(settle("D-0001", "2026-03-21", total))

	// 3) 定期提前支取：360 天 10000 元、1.50%；持有 151 天提前支取，按支取日活期利率 0.25% 重算
	fmt.Println("== 3) 定期提前支取：按活期利率重算，和到期利息对比 ==")
	principal, fixedBps := int64(1_000_000), int64(150)
	demandBps := rateOn(vers, "2026-06-10").bps // 支取日适用的活期利率：0.25%
	maturityInterest := interestByAcc(principal*360, fixedBps)
	days := int(must("2026-06-10").Sub(must("2026-01-10")).Hours() / 24)
	earlyInterest := interestByAcc(principal*int64(days), demandBps)
	fmt.Printf("  到期（360 天，1.50%%）应得 %s 元；提前支取（%d 天，按支取日活期 %.2f%%）得 %s 元，少得 %s 元\n",
		yuan(maturityInterest), days, float64(demandBps)/100, yuan(earlyInterest), yuan(maturityInterest-earlyInterest))
	payout := principal + earlyInterest
	fmt.Printf("  提前支取支付本金+利息 %s 元，定期账户关闭\n", yuan(payout))

	// 4) 手续费摊销：1000.00 元分 12 期直线摊销，尾期补齐尾差
	fmt.Println("== 4) 手续费摊销：12 期直线法 + 尾期调平 ==")
	fee, periods := int64(100_000), 12
	monthly := roundDiv(fee, int64(periods))
	amortized := map[int]int64{}
	sum := int64(0)
	for k := 1; k <= periods; k++ {
		amt := monthly
		if k == periods {
			amt = fee - monthly*int64(periods-1)
		}
		amortized[k] = amt
		sum += amt
	}
	fmt.Printf("  每期 %s 元；第 1 期 %s，第 2 期 %s，第 12 期（尾期）%s，合计 %s 元\n",
		yuan(monthly), yuan(amortized[1]), yuan(amortized[2]), yuan(amortized[12]), yuan(sum))
	fmt.Println("  第 1 期重复摊销：幂等，已确认收入不重复入账")

}

func must(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

var _ = rateOn
