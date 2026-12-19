package main

import "fmt"

func main() {
	// 24 小时的流量权重：凌晨低、晚间高，总和 31.3
	weights := []float64{0.2, 0.2, 0.6, 1.0, 1.4, 1.6, 1.5, 1.4, 1.3, 1.2, 1.2, 1.3,
		1.4, 1.3, 1.2, 1.2, 1.3, 1.5, 1.8, 2.0, 2.2, 2.0, 1.5, 1.0}
	const budget, cpm, supply = 10000.0, 10.0, 2_000_000.0 // 元、元/千次、全天总曝光
	dayCost := supply / 1000 * cpm
	sum := 0.0
	for _, w := range weights {
		sum += w
	}
	for _, mode := range []string{"尽快", "按流量比例"} {
		left, exhaust := budget, 24
		cum := make([]float64, 24)
		for h, w := range weights {
			supplyCost := w / sum * dayCost
			allow := left
			if mode == "按流量比例" {
				allow = budget * w / sum // 本小时只花流量占比对应的额度
			}
			spend := min(supplyCost, allow, left)
			left -= spend
			cum[h] = budget - left
			if left <= 0.01 && exhaust == 24 {
				exhaust = h + 1
			}
		}
		fmt.Printf("%s：第 %d 小时耗尽；6h %.0f 元，12h %.0f 元，24h %.0f 元\n",
			mode, exhaust, cum[5], cum[11], cum[23])
	}
}