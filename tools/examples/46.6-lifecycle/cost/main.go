package main

import "fmt"

const totalTB = 100.0 // 总数据量

type tier struct {
	name     string
	share    float64 // 数据占比
	priceGB  float64 // 每 GB·月
	retrieve float64 // 每 GB 取回成本（仅冷/归档）
	hitRate  float64 // 每月有访问的比例
}

var tiers = []tier{
	{"热（SSD/库）", 0.05, 0.10, 0, 1.0},
	{"温（标准对象）", 0.15, 0.023, 0, 0.5},
	{"冷（低频）", 0.40, 0.010, 0.01, 0.1},
	{"归档", 0.40, 0.004, 0.03, 0.01},
}

func main() {
	gbPerTB := 1024.0
	fmt.Printf("总量 %.0f TB，按访问频率分层\n\n", totalTB)
	fmt.Printf("%-16s %-10s %-14s %-14s %s\n", "层", "占比", "存储成本/月", "取回成本/月", "合计")

	allHot := totalTB * gbPerTB * 0.10
	stored, retrieved := 0.0, 0.0
	for _, t := range tiers {
		gb := totalTB * t.share * gbPerTB
		store := gb * t.priceGB
		get := gb * t.hitRate * t.retrieve
		stored += store
		retrieved += get
		fmt.Printf("%-16s %-10s %-14.0f %-14.0f %.0f\n", t.name,
			fmt.Sprintf("%.0f%%", t.share*100), store, get, store+get)
	}
	tiered := stored + retrieved
	fmt.Printf("\n全热存储：%.0f/月\n分层存储：%.0f/月（省 %.0f%%）\n",
		allHot, tiered, (1-tiered/allHot)*100)
	fmt.Printf("注：取回成本只按“有访问的那部分数据”计，实际还要加请求费与流量费\n")

	// 留存期：删除能省多少
	fmt.Println("\n=== 留存期的影响（假设每年新增 40TB，热层价 0.10/GB·月）===")
	for _, years := range []float64{1, 3, 5} {
		gb := 40 * years * gbPerTB
		fmt.Printf("保留 %v 年：热层 %.0f GB，月成本 %.0f\n", years, gb, gb*0.10)
	}
}
