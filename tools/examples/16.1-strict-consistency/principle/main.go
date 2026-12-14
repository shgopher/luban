package main

// 严格一致性的三笔物理账：光在光纤里的传播下界、石英钟一天漂移多少、
// 时钟误差大于写间隔时能否用物理时间给并发写定序。
// 固定输入：不联网、不取当前时间、不用随机数——本机与远程逐字一致。

import "fmt"

const (
	cFiber = 2.0e8  // 光在光纤中的速度，m/s（真空光速 3e8 ÷ 折射率约 1.5）
	ppm    = 25.0   // 普通石英钟的典型漂移，百万分之一
	daySec = 86400.0 // 一天的秒数
)

// 单向传播时间：距离(km) -> 米 -> 秒 -> 毫秒
func oneWayMS(km float64) float64 {
	return km * 1000 / cFiber * 1000
}

// 时钟误差 eps 能否给间隔 delta 的两个写定序：eps >= delta 就分不出先后
func canOrder(eps, deltaMS float64) bool {
	// 把定序精度换算成毫秒：误差区间不能盖住两个写的时间差
	return eps < deltaMS
}

func main() {
	fmt.Println("链路                距离km   单向ms   往返ms")
	links := []struct {
		name string
		km   float64
	}{
		{"同城", 50},
		{"北京–上海", 1067},
		{"纽约–伦敦", 5570},
		{"中国–美国西海岸", 11000},
	}
	for _, l := range links {
		one := oneWayMS(l.km)
		fmt.Printf("%-18s %7.0f %8.2f %8.2f\n", l.name, l.km, one, 2*one)
	}

	driftMS := ppm * daySec / 1e6 * 1000
	fmt.Printf("\n石英钟 %g ppm：一天漂移 %.0f ms = %.3f s\n", ppm, driftMS, driftMS/1000)

	fmt.Println("\n写间隔 vs 时钟误差（误差单位 ms）：")
	for _, c := range []struct {
		name         string
		deltaMS, eps float64
	}{
		{"同城光纤下界 0.25ms", 0.25, 0.05},
		{"跨洲光纤下界 54ms", 54, 1},
		{"NTP 对齐后 1ms", 1, 5},
		{"PTP 对齐后 0.001ms", 0.001, 0.005},
	} {
		ok := "可定序"
		if !canOrder(c.eps, c.deltaMS) {
			ok = "定序失败"
		}
		fmt.Printf("  %-22s 写间隔 %8.3f 误差 %6.3f -> %s\n", c.name, c.deltaMS, c.eps, ok)
	}

	// 结论：只有误差严格小于写间隔，物理时间才能区分先后；
	// 而跨机误差永远不为零，所以「严格一致要求的物理定序」在分布式系统里不成立。
	fmt.Println("\n结论：误差 >= 写间隔时物理时间定序失败；分布式时钟误差不可能为 0。")
}
