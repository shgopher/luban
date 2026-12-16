// 原理版：三维打分 + 冲突信号，纯标准库；go run . 直接跑。
package main

import "fmt"

// D=差异化 C=变更频率 K=合规，各 0-2 分；Declared 是部门自己报的归属。
type Cap struct {
	Name     string
	D, C, K  int
	Declared string
}

// 整节唯一判据：总分 >=4 自建，2-3 混合，<=1 买。
func classify(d, c, k int) (int, string) {
	s := d + c + k
	switch {
	case s >= 4:
		return s, "自建"
	case s >= 2:
		return s, "混合"
	default:
		return s, "买"
	}
}

func main() {
	caps := []Cap{
		{"推荐", 2, 2, 1, "自建"}, {"定价", 2, 2, 0, "自建"},
		{"履约调度", 2, 2, 0, "自建"}, {"客服工单", 1, 1, 0, "混合"},
		{"发票", 0, 1, 1, "混合"}, {"风控规则", 1, 2, 0, "混合"},
		{"HR", 0, 0, 1, "自建"}, {"报销", 0, 0, 1, "买"},
		{"短信通道", 0, 0, 0, "买"},
	}
	counts := map[string]int{"自建": 0, "混合": 0, "买": 0}
	conflicts := 0
	fmt.Println("能力       差异化 变更 合规 总分 判据结论 部门申报 冲突")
	for _, cap := range caps {
		s, verdict := classify(cap.D, cap.C, cap.K)
		counts[verdict]++
		clash := "否"
		if verdict != cap.Declared {
			clash = "是"
			conflicts++
		}
		fmt.Printf("%-10s %d      %d    %d    %d    %-8s %-8s %s\n",
			cap.Name, cap.D, cap.C, cap.K, s, verdict, cap.Declared, clash)
	}
	fmt.Println("---")
	fmt.Printf("分布：自建=%d 混合=%d 买=%d\n", counts["自建"], counts["混合"], counts["买"])
	fmt.Printf("冲突信号=%d\n", conflicts)
}
