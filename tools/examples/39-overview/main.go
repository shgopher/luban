package main

import "fmt"

// 尺子一：把总额换成单位成本，看它随量怎么变（参数取自 39.1）
type infra struct{ base, stepSize, step, linear float64 }

func (m infra) monthly(orders float64) float64 {
	steps := float64(int((orders + m.stepSize - 1) / m.stepSize)) // 整档买，不能按小数计费
	return m.base + steps*m.step + orders*m.linear
}
func main() {
	m := infra{12000, 150000, 5500, 0.045}
	for _, n := range []float64{300000, 2400000} {
		c := m.monthly(n)
		fmt.Printf("尺子一 单位成本：%.0f 单 → 月成本 %.0f 元，单均 %.4f 元\n", n, c, c/n)
	}
	fmt.Printf("尺子一 边际地板：%.4f 元/单\n", m.step/m.stepSize+m.linear)
	// 尺子二：承诺折扣要划算，使用率得过高线（39.4 的示例价）
	rate := 0.78 / 1.20
	fmt.Printf("尺子二 承诺盈亏平衡：%.0f%%（每月 %.1f 小时）\n", rate*100, rate*730)
	// 尺子三：账单多了 45350 元，拆成量、价、新增三份（39.5 的两月账）
	volume, price, fresh := 26350.0, 1000.0, 18000.0
	fmt.Printf("尺子三 账单拆解：量 +%.0f 价 +%.0f 新增 +%.0f = +%.0f 元\n",
		volume, price, fresh, volume+price+fresh)
	fmt.Printf("尺子三 总额：120000 → %.0f 元，单位成本 0.24 → 0.30 元/单\n", 120000+volume+price+fresh)
}
