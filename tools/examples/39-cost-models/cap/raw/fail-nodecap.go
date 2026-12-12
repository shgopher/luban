package main

// 失败路径 1：把「标称容量 143 QPS」当成「安全容量」填进模型（漏掉 70% 水位折算）。
// 做法与 ../principle/main.go 相同，只有 nodeCap 一个参数被改坏。
import (
	"fmt"
	"math"
)

func main() {
	load := []float64{300, 260, 240, 230, 250, 350, 600, 900, 1200, 1400, 1500, 1600,
		1500, 1450, 1400, 1500, 1700, 2000, 2300, 2600, 2800, 2200, 1500, 800}
	const nodeCap, fixed = 143.0, 800.0 // 错：143 是标称，安全容量应折算为 100
	peak := 0.0
	for _, q := range load {
		if q > peak {
			peak = q
		}
	}
	n := math.Ceil(peak / nodeCap)
	fmt.Printf("错用标称容量 %.0f：按峰值配 %v 台、%.0f 元/月\n", nodeCap, int(n), n*fixed)
	fmt.Printf("峰值实际水位：%.0f / (%.0f × %v) = %.1f%%（远超 70%% 安全线）\n",
		peak, nodeCap, int(n), peak/(nodeCap*n)*100)
	fmt.Printf("按 1/(1-ρ) 估算排队放大：%.1f 倍\n", 1/(1-peak/(nodeCap*n)))
}
