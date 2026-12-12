package main

import (
	"fmt"
	"math"
)

// 变更成本模型：把 B 个变更合成一次发布。
// 固定成本 c 被摊薄（c/B）；失败概率随 B 上升（1-(1-p)^B）；
// 失败代价也随 B 上升（C0 + k·B：要回滚的变更越多、爆炸半径越大）。
// 三股力量合起来，每变更期望成本才有极小点——模型里少一项，结论就会变成"批量越大越省"。
type model struct {
	c  float64 // 每次发布的固定成本（值守、回归、灰度观察）
	p  float64 // 单个变更引入失败的概率
	C0 float64 // 失败的基线代价（定位、通报、单变更回滚）
	k  float64 // 每多一个变更，失败代价增加多少（回滚复杂度、影响面）
}

func (m model) failProb(b int) float64 { return 1 - math.Pow(1-m.p, float64(b)) }
func (m model) failCost(b int) float64 { return m.C0 + m.k*float64(b) }

func (m model) perChange(b int) float64 {
	return (m.c + m.failProb(b)*m.failCost(b)) / float64(b)
}

func best(m model, cap int) (int, float64) {
	bi, bc := 1, m.perChange(1)
	for b := 1; b <= cap; b++ {
		if c := m.perChange(b); c < bc {
			bi, bc = b, c
		}
	}
	return bi, bc
}

func main() {
	m := model{c: 2000, p: 0.02, C0: 100000, k: 5000}

	fmt.Println("【一】每变更期望成本 = (发布固定成本 + 失败概率 × 失败代价) / 批量")
	fmt.Printf("%-6s %10s %12s %14s %12s\n", "批量", "失败概率", "失败代价", "每批总成本", "每变更成本")
	for _, b := range []int{1, 2, 4, 8, 16, 32, 64} {
		fmt.Printf("%-6d %9.2f%% %12.0f %14.0f %12.0f\n",
			b, m.failProb(b)*100, m.failCost(b), m.c+m.failProb(b)*m.failCost(b), m.perChange(b))
	}

	b1, c1 := best(m, 400)
	fmt.Printf("\n【二】最优批量 B* = %d，每变更成本 %.0f 元；B=1 时 %.0f 元，省 %.0f%%\n",
		b1, c1, m.perChange(1), (1-c1/m.perChange(1))*100)

	fmt.Println("\n【三】敏感度：失败代价里“随批量增长”的部分（k）决定曲线形状")
	fmt.Printf("%-6s %8s %14s %14s %s\n", "k", "最优批量", "每变更成本", "B=64 成本", "含义")
	for _, k := range []float64{0, 5000, 20000} {
		mm := m
		mm.k = k
		b2, c2 := best(mm, 400)
		meaning := "批量越大越省（没有最优，只有上限）"
		if k > 0 {
			meaning = "存在极小点，超过就变贵"
		}
		fmt.Printf("%-6.0f %8d %14.0f %14.0f %s\n", k, b2, c2, mm.perChange(64), meaning)
	}

	fmt.Println("\n【四】四种常见做法，折算成每变更成本（p=2%、C0=10 万、k=5000、c=2000）")
	cases := []struct {
		name string
		b    int
	}{
		{"每个变更单独发布", 1},
		{"每周批量（约 8 个变更）", 8},
		{"变更冻结后集中发布（约 32 个）", 32},
		{"冻结 + 假装回滚不要钱（k=0）", 32},
	}
	for _, cs := range cases {
		if cs.name == "冻结 + 假装回滚不要钱（k=0）" {
			mm := m
			mm.k = 0
			fmt.Printf("%-34s 每变更成本 %.0f 元（少算一项，结论反向）\n", cs.name, mm.perChange(cs.b))
			continue
		}
		fmt.Printf("%-34s 每变更成本 %.0f 元\n", cs.name, m.perChange(cs.b))
	}
}
