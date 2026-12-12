package main

import (
	"fmt"
	"math"
)

const (
	peakQPS   = 900.0 // 峰值
	perPodQPS = 120.0 // 单 Pod 能扛的 QPS
	azs       = 3     // 可用区数
)

func main() {
	fmt.Println("=== 副本分布与失败域 ===")
	fmt.Printf("峰值 %.0f QPS，单 Pod %.0f QPS，%d 个可用区，滚动 maxUnavailable=25%%\n\n",
		peakQPS, perPodQPS, azs)
	fmt.Printf("%-6s %-6s %-10s %-14s %-12s %s\n", "副本", "每AZ", "正常容量", "滚动(-25%)", "单AZ故障", "判定")

	for _, r := range []int{9, 12, 15} {
		perAZ := r / azs
		steady := float64(r) * perPodQPS
		down := int(math.Ceil(float64(r) * 0.25))
		roll := float64(r-down) * perPodQPS
		azDown := float64(r-perAZ) * perPodQPS

		verdict := "OK"
		if roll < peakQPS || azDown < peakQPS {
			verdict = "不满足峰值"
		}
		fmt.Printf("%-6d %-6d %-10.0f %-14.0f %-12.0f %s\n", r, perAZ, steady, roll, azDown, verdict)
	}

	// 反推：要扛住“单 AZ 故障 + 峰值”，至少多少副本
	need := int(math.Ceil(peakQPS / (perPodQPS * (1 - 1.0/azs))))
	needAZ := int(math.Ceil(float64(need)/azs)) * azs
	minAvailable := int(math.Ceil(peakQPS / perPodQPS))
	maxUnavailable := needAZ - minAvailable

	fmt.Printf("\n单 AZ 故障仍扛峰值：至少 %d 副本 → 按 AZ 均匀放为 %d 副本（每 AZ %d）\n",
		need, needAZ, needAZ/azs)
	fmt.Printf("滚动发布时至少要保持 %d 个可用副本 → maxUnavailable ≤ %d 个（%d%%）\n",
		minAvailable, maxUnavailable, maxUnavailable*100/needAZ)
	fmt.Printf("冗余系数 = %d / %d = %.2f（即“为故障多备 %.0f%% 的容量”）\n",
		needAZ, minAvailable, float64(needAZ)/float64(minAvailable),
		(float64(needAZ)/float64(minAvailable)-1)*100)
}
