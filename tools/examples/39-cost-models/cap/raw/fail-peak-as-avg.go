package main

// 失败路径 2：把「日均 QPS」当成「峰值 QPS」买固定容量。
// 输出里 gap 是峰值时段接不住的请求量：模型不会报错，只会给出一张看着很省的账单。
import (
	"fmt"
	"math"
)

func main() {
	load := []float64{300, 260, 240, 230, 250, 350, 600, 900, 1200, 1400, 1500, 1600,
		1500, 1450, 1400, 1500, 1700, 2000, 2300, 2600, 2800, 2200, 1500, 800}
	const nodeCap, fixed = 100.0, 800.0
	sum, peak := 0.0, 0.0
	for _, q := range load {
		sum += q
		if q > peak {
			peak = q
		}
	}
	avg := sum / float64(len(load))
	n := math.Ceil(avg / nodeCap) // 错：拿均值当峰值
	fmt.Printf("错用日均 %.0f QPS 配容量：%v 台、%.0f 元/月\n", avg, int(n), n*fixed)
	gap := peak - n*nodeCap
	hours, overflow := 0, 0.0
	for _, q := range load {
		if q > n*nodeCap {
			hours++
			overflow += q - n*nodeCap
		}
	}
	fmt.Printf("峰值 %.0f QPS 时有 %.0f QPS 接不住，一天 %d 个小时超载\n", peak, gap, hours)
	fmt.Printf("一天累计削掉 %.0f QPS·h（%.0f 百万请求/月）；省下 %.0f 元/月，折合每百万被削请求 %.1f 元\n",
		overflow, overflow*30*3600/1e6, fixed*(math.Ceil(peak/nodeCap)-n),
		fixed*(math.Ceil(peak/nodeCap)-n)/(overflow*30*3600/1e6))
}
