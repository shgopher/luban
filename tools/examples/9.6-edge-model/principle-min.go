// 9.6 原理版核心：三条算式判「下沉划不划算」，数字与正文手算逐项对齐。
package main

import "fmt"

const (
	reqM   = 25920.0 // 百万请求/月：1 万 QPS × 30 天
	edge   = 3.175   // 元/百万：边缘请求费 3.0 + CPU 0.175
	center = 1.0     // 元/百万：中心处理摊销
	origin = 0.06    // 元/GB：边缘→中心回源流量
	base   = 75.0    // ms：不走边缘的基线 10+40+25
)

func originCost(sizeB float64) float64 { return sizeB * 1e6 / 1e9 * origin }

func latency(s float64) float64 { // s=本地完成比例；走边缘时回源多一跳执行
	return s*(10+4+0.002*200) + (1-s)*(10+4+40+25)
}

func main() {
	fmt.Println("本地完成 | 平均延迟ms | p99ms | 20KB月成本万元 | 200KB月成本万元")
	for _, s := range []float64{0, 0.5, 0.8, 1.0} {
		c20 := (s*edge + (1-s)*(center+originCost(20000))) * reqM / 1e4
		c200 := (s*edge + (1-s)*(center+originCost(200000))) * reqM / 1e4
		p, lat := 79.0, latency(s)
		if s == 0 { // 不走边缘：基线，不经过那一跳
			p, lat = 75.0, base
		} else if 1-s <= 0.01 {
			p = 14.0
		}
		fmt.Printf("%.0f%% | %.1f | %.0f | %.2f | %.2f\n", s*100, lat, p, c20, c200)
	}
	thr := (edge - center) / (1e6 / 1e9 * origin)
	fmt.Printf("临界响应 = (边缘费-中心费)/单位回源成本 = %.0f B ≈ %.1f KiB\n", thr, thr/1024)
	for _, size := range []float64{20000, 200000} {
		r := edge / (center + originCost(size))
		fmt.Printf("%.0fKB 前置拦截需挡掉 %.1f%%\n", size/1000, r*100)
	}
}
