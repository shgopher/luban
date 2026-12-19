package main

import "fmt"

func main() {
	var a, b, e [9]bool // 下标就是设备编号 1..8
	for _, id := range []int{1, 2, 3, 4, 5} {
		a[id] = true // 标签包 A
	}
	for _, id := range []int{4, 5, 6, 7} {
		b[id] = true // 上传包 B
	}
	for _, id := range []int{5, 7} {
		e[id] = true // 排除包 E
	}

	var inter, union, deliver []int
	for i := 1; i <= 8; i++ {
		if a[i] && b[i] {
			inter = append(inter, i) // 交集：同时在两个包里
		}
		if a[i] || b[i] {
			union = append(union, i) // 并集：至少在其中一个包里
		}
		if (a[i] || b[i]) && !e[i] {
			deliver = append(deliver, i) // 差集：并集里去掉排除包
		}
	}
	fmt.Println("=== 手算例子：8 台设备（正文时间线）===")
	fmt.Printf("标签包 A             = %v（%d 台）\n", []int{1, 2, 3, 4, 5}, 5)
	fmt.Printf("上传包 B             = %v（%d 台）\n", []int{4, 5, 6, 7}, 4)
	fmt.Printf("交集 A ∩ B           = %v（%d 台）\n", inter, len(inter))
	fmt.Printf("并集 A ∪ B           = %v（%d 台）\n", union, len(union))
	fmt.Printf("排除包 E             = %v（%d 台）\n", []int{5, 7}, 2)
	fmt.Printf("可投放 (A ∪ B) − E   = %v（%d 台）\n", deliver, len(deliver))
	fmt.Printf("匹配率 60%% 时可触达  = int(%d × 0.60) = %d 台\n",
		len(deliver), int(float64(len(deliver))*0.60))
}