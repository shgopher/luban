package main

import (
	"fmt"
	"math"
)

type stage struct {
	name string
	rtt  float64
}

// 从用户视角的三层 RTT（量级）
var stages = []stage{{"边缘", 20}, {"区域", 60}, {"中心", 150}}

type feature struct {
	name   string
	budget float64 // 延迟预算（ms）
	data   string  // 数据所在层
}

var features = []feature{
	{"静态内容 / AB 配置", 50, "边缘"},
	{"商品列表（区域缓存）", 80, "区域"},
	{"个性化推荐（区域画像）", 120, "区域"},
	{"风控名单校验", 100, "边缘"},
	{"下单（中心库存/订单）", 300, "中心"},
	{"支付回调（中心账务）", 500, "中心"},
}

func rttOf(name string) float64 {
	for _, s := range stages {
		if s.name == name {
			return s.rtt
		}
	}
	return 0
}

// 计算层 compute、数据层 data 时的有效延迟
func effective(compute, data string) float64 {
	c, d := rttOf(compute), rttOf(data)
	return c + math.Abs(c-d) + 2 // +2ms 处理时间
}

func main() {
	fmt.Println("=== 计算层 × 数据层：有效延迟（ms），✓=满足预算 ✗=超预算 ===")
	fmt.Printf("%-24s %-6s", "功能", "数据")
	for _, s := range stages {
		fmt.Printf(" %-14s", s.name)
	}
	fmt.Println()

	for _, f := range features {
		fmt.Printf("%-24s %-6s", f.name, f.data)
		for _, s := range stages {
			v := effective(s.name, f.data)
			mark := "✗"
			if v <= f.budget {
				mark = "✓"
			}
			fmt.Printf(" %8.0f%s      ", v, mark)
		}
		fmt.Println()
	}

	fmt.Println("\n=== 数据下沉到边缘，能省多少 ===")
	fmt.Printf("%-24s %-10s %-10s %-8s %s\n", "功能", "当前最优(ms)", "下沉后(ms)", "收益", "前提")
	for _, f := range features {
		cur := effective(f.data, f.data)
		edgeData := effective("边缘", "边缘")
		switch f.data {
		case "边缘":
			fmt.Printf("%-24s %-12.0f %-12.0f %-8s %s\n", f.name, cur, edgeData, "—", "已经下沉")
		case "中心":
			fmt.Printf("%-24s %-12.0f %-12s %-8s %s\n", f.name, cur, "—", "—", "不可行：写路径必须回中心")
		default:
			fmt.Printf("%-24s %-12.0f %-12.0f %-8.0f %s\n", f.name, cur, edgeData, cur-edgeData,
				"数据可下发且能容忍陈旧")
		}
	}
}
