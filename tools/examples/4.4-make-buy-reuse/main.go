package main

import (
	"fmt"
	"math"
)

type comp struct {
	name    string
	monthly float64 // 首年每月成本（万元）
	grow    float64 // 每个合同年的增长率
}

type plan struct {
	name  string
	init  float64 // 一次性：接入 / 迁移 / 机房改造 / 合规整改
	exit  float64 // 第 3 年末退出成本（单列）
	comps []comp
}

func (p plan) monthCost(m int) float64 { // m 从 0 开始
	y := m / 12
	sum := 0.0
	for _, c := range p.comps {
		sum += c.monthly * math.Pow(1+c.grow, float64(y))
	}
	return sum
}

func (p plan) yearCost(y int) float64 { // 第 y 年（1..3）的 12 个月
	s := 0.0
	for m := (y - 1) * 12; m < y*12; m++ {
		s += p.monthCost(m)
	}
	if y == 1 {
		s += p.init
	}
	return s
}

func (p plan) total3() float64 { return p.yearCost(1) + p.yearCost(2) + p.yearCost(3) }

func (p plan) cum(m int) float64 { // 第 m 个月末的累计成本
	s := p.init
	for i := 0; i < m; i++ {
		s += p.monthCost(i)
	}
	return s
}

// 回本点：自建累计成本第一次低于“买”的月份；36 个月未追上返回 0
func payback(self, buy plan) int {
	for m := 1; m <= 36; m++ {
		if self.cum(m) < buy.cum(m) {
			return m
		}
	}
	return 0
}

func main() {
	// 场景：核心定价/风控能力，跟 GMV 走；以下单价均为示例，按自身账单替换。
	self := plan{"自建", 200, 0, []comp{
		{"研发+SRE 8 人", 28.8, 0.08}, // 8 人 × 3.6 万/人月
		{"云资源", 80.0 / 12, 0.35},   // 首年 80 万/年
		{"许可", 15.0 / 12, 0.0},
		{"合规审计", 15.0 / 12, 0.10},
	}}
	buy := plan{"买", 40, 100, []comp{
		{"对接运营 1.5 人", 5.4, 0.08},
		{"订阅费", 32, 0.38}, // (1+15% 涨价) × (1+20% 用量) - 1
		{"定制/集成", 20.0 / 12, 0.15},
	}}
	reuse := plan{"复用", 60, 40, []comp{
		{"适配+对接 2 人", 7.2, 0.08},
		{"平台分摊", 36.0 / 12, 0.10},
		{"云资源", 20.0 / 12, 0.35},
		{"协调成本", 14.4 / 12, 0.10}, // 每年 4 人月
	}}

	fmt.Println("== 1. 三年总成本（万元，不含退出成本） ==")
	fmt.Println("方案 | 初始 | 第1年 | 第2年 | 第3年 | 3年合计 | 退出成本")
	for _, p := range []plan{self, buy, reuse} {
		fmt.Printf("%s | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f\n", p.name, p.init,
			p.yearCost(1)-p.init, p.yearCost(2), p.yearCost(3), p.total3(), p.exit)
	}
	fmt.Printf("含退出成本合计：自建 %.1f，买 %.1f，复用 %.1f\n",
		self.total3()+self.exit, buy.total3()+buy.exit, reuse.total3()+reuse.exit)

	fmt.Println("\n== 2. 回本点（自建 vs 买） ==")
	if m := payback(self, buy); m > 0 {
		fmt.Printf("第 %d 个月（%.1f 年）自建累计成本首次低于买；3 年末自建省 %.1f 万\n",
			m, float64(m)/12, buy.total3()-self.total3())
	} else {
		fmt.Printf("36 个月未回本，买便宜 %.1f 万\n", self.total3()-buy.total3())
	}
	fmt.Printf("复用相对买：3 年省 %.1f 万\n", buy.total3()-reuse.total3())

	fmt.Println("\n== 3. 敏感性：订阅年涨幅 × 用量年增长 → 自建回本月份 ==")
	fmt.Println("用量增长\\订阅年涨 | 8% | 15% | 22% | 30%")
	for _, vol := range []float64{0, 0.10, 0.20, 0.30} {
		fmt.Printf("用量 +%.0f%%", vol*100)
		for _, price := range []float64{0.08, 0.15, 0.22, 0.30} {
			b := plan{"买", 40, 0, []comp{
				buy.comps[0], {"订阅费", 32, (1+price)*(1+vol) - 1}, buy.comps[2]}}
			if m := payback(self, b); m > 0 {
				fmt.Printf(" | %d 月", m)
			} else {
				fmt.Printf(" | 不回本")
			}
		}
		fmt.Println()
	}

	fmt.Println("\n== 4. 敏感性：适配超支 × 协调成本 → 复用 3 年合计 ==")
	fmt.Println("适配超支 | 1× | 1.5× | 2×")
	for _, coord := range []float64{1.2, 2.4} {
		fmt.Printf("协调 %.1f 万/月", coord)
		for _, mult := range []float64{1, 1.5, 2} {
			r := plan{"复用", 60 * mult, 40, []comp{
				reuse.comps[0], reuse.comps[1], reuse.comps[2], {"协调成本", coord, 0.10}}}
			fmt.Printf(" | %.1f 万", r.total3())
		}
		fmt.Println()
	}

	fmt.Println("\n== 5. 首年月度成本结构 ==")
	for _, p := range []plan{self, buy, reuse} {
		total := p.monthCost(0)
		fmt.Printf("%s（%.2f 万/月）：", p.name, total)
		for _, c := range p.comps {
			fmt.Printf("%s %.1f%%  ", c.name, c.monthly/total*100)
		}
		fmt.Println()
	}
}
