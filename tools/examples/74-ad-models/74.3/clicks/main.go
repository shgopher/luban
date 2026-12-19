package main

import "fmt"

func main() {
	const clicks, cpc = 6000, 0.60
	for _, invalid := range []float64{0.05, 0.10, 0.20} {
		valid := int(float64(clicks) * (1 - invalid))
		fmt.Printf("无效 %.0f%% → 计费点击 %d 笔，收入 %.0f 元（未过滤 %.0f 元）\n",
			invalid*100, valid, float64(valid)*cpc, float64(clicks)*cpc)
	}
}