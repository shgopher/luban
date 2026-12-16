// 第二篇 L0 运行时底座 · 三把尺子：能装、能等、能扛。
// 纯标准库、固定输入、整数与有限小数，任何机器任何 Go 版本输出逐字一致。
package main

import "fmt"

func main() {
	fmt.Println("第二篇 L0 运行时底座 · 三把尺子（教学模型，输入见正文）")

	// 尺子一：一台机器能装几份服务（容器技术 + 云计算基础）
	cores, memGiB := 16, 64       // 一台 16 核 64GiB 的机器
	vmOverheadCore, vmOverheadGiB := 2, 4 // 每台虚机固定给 guest OS 的开销
	appCore, appGiB := 1, 2       // 每份服务实例占 1 核 2GiB
	vmByCore := cores / (vmOverheadCore + appCore)
	vmByMem := memGiB / (vmOverheadGiB + appGiB)
	vmCount := min(vmByCore, vmByMem)
	ctrByCore := cores / appCore
	ctrByMem := memGiB / appGiB
	ctrCount := min(ctrByCore, ctrByMem)
	fmt.Printf("尺子一 能装：16 核 64GiB 一台机器，每份服务 1 核 2GiB\n")
	fmt.Printf("       虚机每台另留 2 核 4GiB 给 guest OS → 核限 %d 台、内存限 %d 台 → 装 %d 份\n", vmByCore, vmByMem, vmCount)
	fmt.Printf("       容器共享宿主内核、几乎无额外开销 → 核限 %d 个、内存限 %d 个 → 装 %d 份\n", ctrByCore, ctrByMem, ctrCount)
	fmt.Printf("       同一台机器：虚机 %d 份 vs 容器 %d 份，多装 %d 份\n", vmCount, ctrCount, ctrCount-vmCount)

	// 尺子二：一次请求多久能到（网络 + CDN 与边缘）
	// RTT = 2 × 单程距离 / 光速；光在光纤里约 200000 km/s
	const speed = 200000.0 // km/s
	for _, km := range []float64{10, 1000, 10000} {
		rttMs := 2 * km / speed * 1000
		fmt.Printf("尺子二 能等：单程 %.0f km → 往返 %.2f ms\n", km, rttMs)
	}
	fmt.Printf("       边缘 10km 命中 0.10ms vs 跨洲 10000km 回源 100.00ms，差 1000 倍\n")

	// 尺子三：一处挂了影响多大（容器编排 + 地域可用区 + 基础设施安全）
	// 均摊且能自动摘流时，挂 1 个实例影响 = 1/实例数
	for _, n := range []int{1, 2, 4, 10} {
		pct := 100.0 / float64(n)
		fmt.Printf("尺子三 能扛：%2d 个实例均摊，挂 1 个影响 %.1f%% 流量\n", n, pct)
	}
	fmt.Printf("       实例都挤在同一个可用区时，区级故障仍带走 100%%——副本要跨故障域放\n")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
