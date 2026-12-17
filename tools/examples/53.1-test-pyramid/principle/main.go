// 原理版：给定「要覆盖的检查总数」和每层的单次成本/抖动率，
// 算出「金字塔」和「倒金字塔」两种分配的总耗时与一次全绿概率。
// 纯标准库，go run main.go 即可跑；数字用来和正文手算表逐项对拍。
package main

import (
	"fmt"
	"math"
)

type layer struct {
	name  string
	n     int     // 这一层放了多少条检查
	cost  float64 // 单次耗时，秒
	flake float64 // 单次抖动（假失败）概率
}

// greenProb 返回「整层所有检查这次都不抖动」的概率：每条独立，(1-p)^n。
func greenProb(l layer) float64 {
	return math.Pow(1-l.flake, float64(l.n))
}

func report(title string, layers []layer) {
	var totalTime float64
	allGreen := 1.0
	fmt.Printf("%s\n", title)
	fmt.Printf("  %-10s %6s %10s %12s\n", "层", "条数", "耗时(秒)", "全绿概率")
	for _, l := range layers {
		t := float64(l.n) * l.cost
		g := greenProb(l)
		totalTime += t
		allGreen *= g
		fmt.Printf("  %-10s %6d %10.3f %12.4f\n", l.name, l.n, t, g)
	}
	fmt.Printf("  %-10s %6d %10.3f %12.4f\n", "合计", sumN(layers), totalTime, allGreen)
	fmt.Printf("  一次全绿约 %.1f%%，也就是约 %.1f%% 的概率至少有一条莫名变红\n\n",
		allGreen*100, (1-allGreen)*100)
}

func sumN(ls []layer) int {
	n := 0
	for _, l := range ls {
		n += l.n
	}
	return n
}

func main() {
	// 同一个目标：覆盖 100 条检查。两层分配方式不同，总量都是 100。
	// 单次成本/抖动率是固定事实，不随分配方式改变。
	u := layer{"单元", 0, 0.005, 0.001}
	i := layer{"集成", 0, 0.5, 0.01}
	e := layer{"端到端", 0, 30, 0.05}

	pyramid := []layer{
		{name: "单元", n: 70, cost: u.cost, flake: u.flake},
		{name: "集成", n: 25, cost: i.cost, flake: i.flake},
		{name: "端到端", n: 5, cost: e.cost, flake: e.flake},
	}
	cone := []layer{
		{name: "单元", n: 5, cost: u.cost, flake: u.flake},
		{name: "集成", n: 25, cost: i.cost, flake: i.flake},
		{name: "端到端", n: 70, cost: e.cost, flake: e.flake},
	}

	fmt.Println("同样覆盖 100 条检查，两种分层的代价（成本/抖动率为固定输入）")
	fmt.Println()
	report("A. 金字塔：底大顶小", pyramid)
	report("B. 倒金字塔（冰淇淋圆锥）：底小顶大", cone)
}
