package main

import "fmt"

func main() {
	const req = 100000
	const fill, ctr, cvr = 0.60, 0.020, 0.050
	imp := int(float64(req) * fill)
	clk := int(float64(imp) * ctr)
	conv := int(float64(clk) * cvr)

	fmt.Println("=== 74.1 四段漏斗：10 万次广告请求 ===")
	fmt.Printf("请求 %d → 曝光 %d（填充率 %.0f%%）→ 点击 %d（CTR %.1f%%）→ 转化 %d（CVR %.1f%%）\n",
		req, imp, fill*100, clk, ctr*100, conv, cvr*100)
	fmt.Printf("事件量比 曝光:点击:转化 = 1 : %.3f : %.4f\n", float64(clk)/float64(imp), float64(conv)/float64(imp))

	const cpm, cpc, cpa = 12.0, 0.60, 30.0
	revCPM := float64(imp) / 1000 * cpm
	revCPC := float64(clk) * cpc
	revCPA := float64(conv) * cpa
	fmt.Println("\n=== 同一批流量的三种计费口径 ===")
	fmt.Printf("CPM %5.2f 元/千次曝光 → 收入 %8.0f 元，折合 eCPM %6.2f 元\n", cpm, revCPM, revCPM/float64(imp)*1000)
	fmt.Printf("CPC %5.2f 元/次点击   → 收入 %8.0f 元，折合 eCPM %6.2f 元\n", cpc, revCPC, revCPC/float64(imp)*1000)
	fmt.Printf("CPA %5.2f 元/次转化   → 收入 %8.0f 元，折合 eCPM %6.2f 元\n", cpa, revCPA, revCPA/float64(imp)*1000)

	convHalf := int(float64(clk) * cvr * 0.5)
	revCPA2 := float64(convHalf) * cpa
	fmt.Printf("\n转化率从 5.0%% 跌到 2.5%%：转化 %d → %d，CPA 收入 %.0f → %.0f 元；CPM 收入仍是 %.0f 元\n",
		conv, convHalf, revCPA, revCPA2, revCPM)

	fmt.Println("\n=== 端到端延迟预算（P99 100ms）===")
	total := 0.0
	for _, s := range []struct {
		name string
		ms   float64
	}{{"候选/召回", 20}, {"粗排", 10}, {"精排", 35}, {"事件落库", 2}, {"网络与渲染", 20}} {
		total += s.ms
		fmt.Printf("%-12s %5.1f ms\n", s.name, s.ms)
	}
	fmt.Printf("合计 %.1f ms，余量 %.1f ms\n", total, 100-total)
}