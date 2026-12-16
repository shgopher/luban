// 收益模型的四笔账，纯标准库，输入写死，输出与机器无关。
// 对应正文 4.1「原理版」。
package main

import "fmt"

func main() {
	// 账一：增收。支付成功率 98.2%→99.1%，+0.9 个百分点。
	// 日订单 10000，客单价 200，兑现率 60%，一年 250 个业务日。
	orders := 10000.0
	uplift := 0.009          // 0.9 个百分点 = 0.009
	unitValue := 200.0       // 客单价（元）
	realize := 0.60          // 兑现率
	days := 250.0            // 业务日
	extraPerDay := orders * uplift * realize
	annual := extraPerDay * unitValue * days
	pess := annual * 0.8 * 0.8 * 0.8 // 三乘数各打八折
	fmt.Printf("uplift_extra_orders_per_day=%.1f\n", extraPerDay)
	fmt.Printf("revenue_annual=%.2f wan\n", annual/10000)
	fmt.Printf("revenue_pessimistic=%.2f wan\n", pess/10000)

	// 账二：折现。折现率 10%，年收益 100 万，看三年累计现值。
	rate := 0.10
	base := 100.0 // 年收益 100 万
	sum := 0.0
	for _, y := range []int{1, 2, 3} {
		df := 1.0
		for i := 0; i < y; i++ {
			df /= (1 + rate)
		}
		sum += df
		fmt.Printf("discount_y%d_factor=%.3f pv=%.1f_wan\n", y, df, base*df)
	}
	naive := float64(3) * base
	fmt.Printf("discount_3y_sum=%.3f naive_3y=%.1f_wan overstatement=%.1f%%\n", sum, naive, (naive-base*sum)/(naive)*100)

	// 账三：避险。EL = P × L；稳态净 = EL − 年运维；首年净 = EL − 投入 − 年运维。
	type risk struct {
		name string
		p, l float64 // 年概率，单次损失（万元）
		capex, opex float64 // 一次性投入、年运维（万元）
	}
	risks := []risk{
		{"primary_db_down", 0.30, 200, 40, 15},
		{"data_delete_no_backup", 0.20, 500, 20, 5},
		{"data_breach", 0.05, 2000, 30, 8},
	}
	for _, r := range risks {
		el := r.p * r.l
		steady := el - r.opex
		first := el - r.capex - r.opex
		fmt.Printf("risk=%s EL=%.1f_wan steady=%.1f_wan first_year=%.1f_wan\n", r.name, el, steady, first)
	}

	// 账四：提效。CI 25→8 分钟，20 人×2 次/日，折算率 30%，250 日，8 小时/人日，2000 元/人日。
	savedMin := 25 - 8
	perDay := 20 * 2
	minutes := float64(savedMin * perDay)
	hours := minutes / 60
	rateEff := 0.30
	personDays := hours * rateEff * days / 8
	money := personDays * 2000
	fmt.Printf("efficiency_saved_min_per_day=%.0f hours=%.2f\n", minutes, hours)
	fmt.Printf("efficiency_person_days=%.2f money=%.2f_wan\n", personDays, money/10000)
}
