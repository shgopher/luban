package main

import "fmt"

// infra 是成本模型的最小结构：固定、阶梯、线性。
type infra struct {
	baseMonthly, stepSize, stepMonthly, linearPerOrder float64
}

func (in infra) monthly(orders float64) float64 {
	steps := 0.0
	if orders > 0 {
		steps = float64(int((orders + in.stepSize - 1) / in.stepSize)) // ceil：容量只能整档买
	}
	return in.baseMonthly + steps*in.stepMonthly + orders*in.linearPerOrder
}

func main() {
	const (
		price, payRate                          = 120.0, 0.006
		logistics, service, linearInfra         = 8.0, 1.5, 0.045
		monthlyFixed, cac, churn, ordersPerUser = 348000.0, 120.0, 0.10, 0.5
	)
	varCost := price*payRate + logistics + service + linearInfra
	margin := price - varCost
	in := infra{12000, 150000, 5500, linearInfra}

	fmt.Printf("变动成本 %.3f 元，贡献毛利 %.3f 元，毛利率 %.1f%%\n", varCost, margin, margin/price*100)
	fmt.Println("订单量   档数  月成本(元)   单均(元)  边际(元)")
	for _, v := range []float64{300000, 600000, 1200000, 2400000} {
		total := in.monthly(v)
		steps := float64(int((v + in.stepSize - 1) / in.stepSize))
		fmt.Printf("%.0f  %.0f  %.0f  %.4f  %.4f\n",
			v, steps, total, total/v, in.stepMonthly/in.stepSize+in.linearPerOrder)
	}
	// 盈亏平衡的分子只放固定+阶梯；线性项已在贡献毛利里按单扣过，不能再算一次。
	fixedAt600k := in.baseMonthly + 4*in.stepMonthly + monthlyFixed
	monthMargin := margin * ordersPerUser
	fmt.Printf("盈亏平衡 %.0f 单/月；LTV %.2f 元；LTV/CAC %.2f；CAC 回本 %.2f 月\n",
		fixedAt600k/margin, monthMargin/churn, monthMargin/churn/cac, cac/monthMargin)
}
