package main

import "fmt"

type item struct {
	id   string
	days int
}

func sum(items []item) int {
	total := 0
	for _, it := range items {
		total += it.days
	}
	return total
}

func main() {
	baseline := []item{{"REQ-1041", 4}, {"REQ-1042", 3}, {"REQ-1043", 3}}
	capacity := 10
	cr := item{"CR-2026-041", 3}
	swapOut := "REQ-1043"

	fmt.Printf("基线 %d 人日：", sum(baseline))
	for _, it := range baseline {
		fmt.Printf("%s=%d ", it.id, it.days)
	}
	fmt.Printf("| 容量 %d 人日\n", capacity)
	fmt.Printf("直接加：%d+%d=%d，超出 %d 人日 -> 拒绝\n", sum(baseline), cr.days, sum(baseline)+cr.days, sum(baseline)+cr.days-capacity)

	var after []item
	for _, it := range baseline {
		if it.id != swapOut {
			after = append(after, it)
		}
	}
	after = append(after, cr)
	fmt.Printf("等量交换：换出 %s，换入 %s，%d-%d+%d=%d，容量余 %d 人日 -> 放行\n",
		swapOut, cr.id, sum(baseline), 3, cr.days, sum(after), capacity-sum(after))

	costs := []int{1, 4, 10, 35, 100}
	names := []string{"需求", "设计", "编码", "测试", "上线后"}
	fmt.Println("同一条 3 人日变更的阶段代价（经典倍数量级）：")
	for i, c := range costs {
		fmt.Printf("%s %d 人日 × %d = %d 人日\n", names[i], cr.days, c, cr.days*c)
	}
}
