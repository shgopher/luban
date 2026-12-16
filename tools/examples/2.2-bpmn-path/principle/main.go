// 原理版：把 BPMN 路径的「串行相加、并行取最大、按概率加权」写成能跑的账。
// 固定输入，纯标准库；go run main.go 即可复现正文里的 55/97/65/63.56。
package main

import "fmt"

type node struct {
	p int // 概率用整数百分点表示：72 = 0.72，避免浮点误差
	t int // 时长（分钟）
}

type nodes map[string]int

func par(ds ...int) int {
	m := ds[0]
	for _, d := range ds[1:] {
		if d > m {
			m = d
		}
	}
	return m
}

// paths 只认三条形如「提交→主管→…→打款」的链路；驳回链路把提交、主管各走两遍。
func paths(n nodes) map[string]node {
	checks := par(n["Task_Invoice"], n["Task_Budget"])
	return map[string]node{
		"正常": {72, n["Task_Submit"] + n["Task_Approve"] + n["Task_Finance"] + checks + n["Task_Pay"]},
		"驳回": {18, n["Task_Submit"] + n["Task_Approve"] + n["Task_Fix"] + n["Task_Submit"] +
			n["Task_Approve"] + n["Task_Finance"] + checks + n["Task_Pay"]},
		"加签": {10, n["Task_Submit"] + n["Task_Approve"] + par(n["Task_Legal"], n["Task_Finance"]) +
			checks + n["Task_Pay"]},
	}
}

func expected(n nodes) float64 {
	var sum float64
	for _, v := range paths(n) {
		sum += float64(v.p) / 100 * float64(v.t)
	}
	return sum
}

func main() {
	base := nodes{
		"Task_Submit": 2, "Task_Approve": 10, "Task_Fix": 30,
		"Task_Finance": 15, "Task_Legal": 25, "Task_Invoice": 8,
		"Task_Budget": 6, "Task_Pay": 20,
	}
	p := paths(base)
	fmt.Println("路径  概率  时长(分)  期望贡献(分)")
	for _, name := range []string{"正常", "驳回", "加签"} {
		v := p[name]
		fmt.Printf("%s  p=%.2f  时长=%2d  贡献=%.2f\n", name, float64(v.p)/100, v.t, float64(v.p)/100*float64(v.t))
	}
	baseE := expected(base)
	fmt.Printf("期望总时长 E[T] = %.2f 分钟\n", baseE)

	fmt.Println("\n单点优化（其余不变）：")
	fmt.Println("优化项  改后E[T]  期望收益  期望降幅")
	for _, c := range []struct {
		label, id string
		v         int
	}{
		{"打款 20→10", "Task_Pay", 10},
		{"财务复核 15→5", "Task_Finance", 5},
		{"退回修改 30→10", "Task_Fix", 10},
		{"发票查验 8→2", "Task_Invoice", 2},
		{"法务会签 25→5", "Task_Legal", 5},
	} {
		changed := nodes{}
		for k, v := range base {
			changed[k] = v
		}
		changed[c.id] = c.v
		e := expected(changed)
		fmt.Printf("%s  %.2f  %.2f  %.1f%%\n", c.label, e, baseE-e, (baseE-e)/baseE*100)
	}

	e8 := 0.82*float64(p["正常"].t) + 0.08*float64(p["驳回"].t) + 0.10*float64(p["加签"].t)
	fmt.Println("\n驳回率 18%→8%：")
	fmt.Printf("E[T] = 0.82×%d + 0.08×%d + 0.10×%d = %.2f 分钟（省 %.2f）\n",
		p["正常"].t, p["驳回"].t, p["加签"].t, e8, baseE-e8)
	fmt.Println("网关密度：网关 6 / 任务 10（含 1 个孤儿提醒任务）= 0.60，经验线 1:1")
}
