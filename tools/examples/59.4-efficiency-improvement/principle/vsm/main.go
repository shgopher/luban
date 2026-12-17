package main

import "fmt"

// stage 是价值流里的一段：通过它要花多少「增值时间」（真的在产出）和多少「等待时间」（排队没人动），单位小时。
type stage struct {
	name  string
	value float64
	wait  float64
}

func main() {
	// 一条需求从提出到上线的 9 段（示例数据，不是某家公司的实测）
	stages := []stage{
		{"需求澄清", 4, 0}, {"等排期", 0, 96}, {"开发", 16, 0},
		{"等评审", 0, 24}, {"评审", 2, 0}, {"等测试环境", 0, 12},
		{"测试", 8, 0}, {"等发布窗口", 0, 48}, {"发布+观察", 1, 0},
	}
	var value, wait, dev float64
	var worst stage
	for _, s := range stages {
		value += s.value
		wait += s.wait
		if s.wait > worst.wait { // 最大的等待就是 TOC 说的约束
			worst = s
		}
		if s.name == "开发" {
			dev = s.value
		}
	}
	total := value + wait
	fmt.Printf("总周期 %.0fh（%.1f 天）｜增值 %.0fh｜等待 %.0fh\n", total, total/24, value, wait)
	fmt.Printf("流动效率 = %.0f / %.0f = %.1f%%（等待占 %.1f%%）\n", value, total, value/total*100, wait/total*100)
	fmt.Printf("约束（最大等待）= %s %.0fh，占全部等待 %.1f%%\n", worst.name, worst.wait, worst.wait/wait*100)
	// 两条假设：只改约束 vs 只提开发速度（开发提速一倍 = 增值时间减半）
	fmt.Printf("假设 A：只把「%s」砍一半 → 总周期 %.0fh → %.0fh（%.1f%%）\n",
		worst.name, total, total-worst.wait/2, -(worst.wait/2)/total*100)
	fmt.Printf("假设 B：只把「开发」提速一倍 → 总周期 %.0fh → %.0fh（%.1f%%）\n",
		total, total-dev/2, -(dev/2)/total*100)
}
