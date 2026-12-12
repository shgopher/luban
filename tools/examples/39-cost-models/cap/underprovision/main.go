package main

import (
	"fmt"
	"math"
)

// 只算「配到峰值 90%」省下的钱与超载量的盈亏平衡，公式与 ../main.go 第三节一致。
func main() {
	load := []float64{300, 260, 240, 230, 250, 350, 600, 900, 1200, 1400, 1500, 1600,
		1500, 1450, 1400, 1500, 1700, 2000, 2300, 2600, 2800, 2200, 1500, 800}
	const nodeCap, fixed, days = 100.0, 800.0, 30.0
	peak := 0.0
	for _, q := range load {
		if q > peak {
			peak = q
		}
	}
	n90 := math.Ceil(peak * 0.9 / nodeCap)
	saving := (math.Ceil(peak/nodeCap) - n90) * fixed
	overflow := 0.0
	for _, q := range load {
		if q > n90*nodeCap {
			overflow += q - n90*nodeCap
		}
	}
	fmt.Printf("按峰值配：%v 台 %.0f 元；配到 90%%：%v 台 %.0f 元\n",
		int(math.Ceil(peak/nodeCap)), math.Ceil(peak/nodeCap)*fixed, int(n90), n90*fixed)
	fmt.Printf("每月省 %.0f 元，每天超载 %.0f QPS·h\n", saving, overflow)
	fmt.Printf("盈亏平衡损失：%.3f 元/QPS·h ≈ %.6f 元/请求\n", saving/(overflow*days), saving/(overflow*days*3600))
}
