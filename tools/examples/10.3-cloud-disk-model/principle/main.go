// 云盘三数换算：给定规格上限与访问模式，反推先撞哪堵墙。
// 只做整数/浮点四则运算，不读本机硬件，任何机器跑出来逐字一致。
package main

import "fmt"

const (
	iopsSpec = 20000  // 规格：IOPS 上限
	tputSpec = 500.0  // 规格：吞吐上限 MB/s
	latIdleS = 0.0002 // 规格：空载单次延迟 0.20ms = 0.0002s
)

// solve 返回：有效 IOPS、吞吐 MB/s、平均延迟 ms、先撞的墙
func solve(targetIOPS float64, kb, qd float64) (float64, float64, float64, string) {
	byTput := tputSpec * 1024 / kb // 带宽封顶换算的 IOPS
	byQD := qd / latIdleS          // 队列能供出的 IOPS
	iops := min(targetIOPS, min(iopsSpec, min(byTput, byQD)))
	tput := iops * kb / 1024  // 吞吐 = IOPS × 块大小
	latMs := qd / iops * 1000 // Little：延迟 = QD / IOPS
	wall := "目标"
	switch {
	case iops == byTput:
		wall = "带宽"
	case iops == byQD:
		wall = "队列深度"
	case iops == iopsSpec:
		wall = "IOPS"
	}
	return iops, tput, latMs, wall
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func main() {
	fmt.Printf("规格：%d IOPS / %.0f MB/s / 空载延迟 %.2fms\n", iopsSpec, tputSpec, latIdleS*1000)
	for _, p := range [][2]float64{{4, 1}, {4, 32}, {16, 32}, {64, 32}} {
		iops, tput, lat, wall := solve(1e9, p[0], p[1])
		fmt.Printf("%2.0fKB QD=%-2.0f IOPS=%-6.0f 吞吐=%6.1fMB/s 延迟=%.2fms 先撞=%s\n",
			p[0], p[1], iops, tput, lat, wall)
	}
	bstar := tputSpec * 1024 / iopsSpec
	fmt.Printf("B*=%.1fKB  跑满 %d IOPS 最少 QD=%.0f\n", bstar, iopsSpec, iopsSpec*latIdleS)
	i, t, l, w := solve(20000, 64, 32)
	fmt.Printf("目标20000/64KB/QD32 → IOPS=%.0f 吞吐=%.1fMB/s 延迟=%.2fms 先撞=%s\n", i, t, l, w)
}
