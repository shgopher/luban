package main

import (
	"fmt"
	"math"
)

// 5.4 原理版：把弹性里最容易被跳过的三笔账算在纸上。
// 账一：追赶延迟——一次反应式扩容从"决定扩"到"新单元能接流量"要多久。
// 账二：配额天花板——需求要的容量与地域配额允许的容量差多少。
// 账三：计费组合——同一种负载，纯按需 / 预留打底 / 加 Spot 分别多少钱。
// 全部固定输入、纯标准库，无时间、无随机数，任何环境逐字一致。

// 账一：把扩容拆成五段，每段给一个典型秒数（来自云监控的公共量级，非承诺值）。
type phase struct {
	name string
	sec  float64
}

func accountOne() {
	fmt.Println("=== 账一：一次反应式扩容要多久 ===")
	fmt.Println("场景：开票日 10 秒间 50→500 QPS，单实例扛 100 QPS，需从 1 台扩到 5 台。")
	phases := []phase{
		{"指标采集", 30},   // 监控聚合周期，最快也就十几秒
		{"伸缩决策", 15},   // 控制器计算期望副本
		{"调度+拉镜像", 25}, // 镜像 200MB 量级、带宽充足时
		{"进程启动", 1},    // Go 静态二进制
		{"就绪预热", 30},   // 连接池、本地缓存打暖
	}
	var total float64
	for _, p := range phases {
		total += p.sec
		fmt.Printf("  %-12s %5.0f 秒\n", p.name, p.sec)
	}
	fmt.Printf("  合计         %5.0f 秒（约 %.1f 分钟）\n", total, total/60)
	// 脉冲持续时间：500 QPS 只持续 120 秒。
	pulseSec := 120.0
	chasePct := math.Min(total, pulseSec) / pulseSec * 100
	fmt.Printf("  脉冲只持续 %.0f 秒；新容量 %.0f 秒后才到位，前 %.0f%% 的脉冲时间都在追赶（容量不足）。\n",
		pulseSec, total, chasePct)
	fmt.Println("  结论：1 分钟内翻倍靠反应式扩容追不上；要靠预留 + 限流兜底。")
	fmt.Println()
}

// 账二：需求容量 vs 配额容量。
func accountTwo() {
	fmt.Println("=== 账二：配额是弹性的天花板 ===")
	fmt.Println("场景：峰值要 500 QPS，单实例 100 QPS，目标 CPU 60%（按 60% 反算多留余量）。")
	wantQPS := 500.0
	perQPS := 100.0
	target := 0.60
	wantUnits := int(math.Ceil(wantQPS / (perQPS * target)))
	fmt.Printf("  需要的实例数 = ceil(%.0f / (%.0f × %.2f)) = %d 台\n", wantQPS, perQPS, target, wantUnits)

	vcpuQuota := 12.0  // 地域 vCPU 配额
	vcpuPer := 2.0     // 每台 2 vCPU
	subnetIP := 4      // 子网可分配 IP 数上限（撞墙的那个配额）
	quotaUnits := int(math.Min(vcpuQuota/vcpuPer, float64(subnetIP)))
	fmt.Printf("  vCPU 配额 %.0f ÷ 每台 %.0f = %.0f 台；子网 IP %d 个 → 实际可扩展上限 %d 台\n",
		vcpuQuota, vcpuPer, vcpuQuota/vcpuPer, subnetIP, quotaUnits)

	gap := wantUnits - quotaUnits
	if gap > 0 {
		fmt.Printf("  需要 %d 台，配额只给 %d 台，缺口 %d 台（%.0f QPS）——扩不出来，且不报「提额」。\n",
			wantUnits, quotaUnits, gap, float64(gap)*perQPS)
	} else {
		fmt.Printf("  需要 %d 台，配额给 %d 台，够用。\n", wantUnits, quotaUnits)
	}
	fmt.Println("  结论：配额要按峰值 ×1.5 提前申请，申请有审批周期。")
	fmt.Println()
}

// 账三：三种计费组合的月成本。单价为示例值，按自己云厂商替换。
func accountThree() {
	fmt.Println("=== 账三：同一种负载，三种买法的账 ===")
	fmt.Println("场景：日峰值 500 QPS、常态 100 QPS；每台扛 100 QPS；峰均比 5。")
	fmt.Println("口径：30 天/月，峰值每天 2 小时，常态每天 22 小时。单价为示例（美元/台·小时）。")
	const (
		days       = 30.0
		peakHours  = 2.0
		baseHours  = 22.0
		peakUnits  = 5.0
		baseUnits  = 1.0
		priceOn    = 0.08 // 按需
		priceRI    = 0.04 // 预留/节省计划，约省 50%
		priceSpot  = 0.02 // Spot，约省 75%
	)
	// 方案 A：全程按需
	a := (baseUnits*baseHours + peakUnits*peakHours) * days * priceOn
	// 方案 B：常态用预留打底，峰值用按需补
	b := baseUnits*baseHours*days*priceRI + peakUnits*peakHours*days*priceOn
	// 方案 C：常态用预留，峰值可中断部分用 Spot
	c := baseUnits*baseHours*days*priceRI + peakUnits*peakHours*days*priceSpot
	fmt.Printf("  A 全程按需        = (%.0f×%.0f + %.0f×%.0f)×%.0f×%.2f = $%.2f/月\n",
		baseUnits, baseHours, peakUnits, peakHours, days, priceOn, a)
	fmt.Printf("  B 预留打底+按需补峰 = %.0f×%.0f×%.0f×%.2f + %.0f×%.0f×%.0f×%.2f = $%.2f/月（省 %.0f%%）\n",
		baseUnits, baseHours, days, priceRI, peakUnits, peakHours, days, priceOn, b, (a-b)/a*100)
	fmt.Printf("  C 预留打底+Spot补峰 = %.0f×%.0f×%.0f×%.2f + %.0f×%.0f×%.0f×%.2f = $%.2f/月（省 %.0f%%）\n",
		baseUnits, baseHours, days, priceRI, peakUnits, peakHours, days, priceSpot, c, (a-c)/a*100)
	fmt.Println("  结论：基线用预留、峰值用按需、可中断部分用 Spot；比例按常态÷峰值定。")
	fmt.Println("  代价：C 省得最多，但 Spot 有 2 分钟中断通知，只适合无状态可重试的活。")
}

func main() {
	fmt.Println("5.4 弹性伸缩：三笔账（固定输入，逐字可复现）")
	fmt.Println()
	accountOne()
	accountTwo()
	accountThree()
}
