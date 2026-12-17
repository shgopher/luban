package main

import (
	"fmt"
	"math"
	"sort"
)

// HPA：期望副本数 = ceil(当前副本数 × 当前利用率 / 目标利用率)。
// 10% 容差内不动，避免指标抖动导致反复扩缩；最后夹在 [min,max] 之间。
func hpaDesired(current int, utilPct, targetPct float64, min, max int) string {
	ratio := utilPct / targetPct
	if ratio >= 0.9 && ratio <= 1.1 {
		return fmt.Sprintf("当前=%d 利用率=%.0f%% 目标=%.0f%% 比例=%.2f 在容差内 -> 保持 %d", current, utilPct, targetPct, ratio, current)
	}
	raw := float64(current) * ratio
	want := int(math.Ceil(raw))
	clamped := want
	note := ""
	if want > max {
		clamped, note = max, fmt.Sprintf("（原始值 %d 超过 max=%d，封顶）", want, max)
	}
	if want < min {
		clamped, note = min, fmt.Sprintf("（原始值 %d 低于 min=%d，托底）", want, min)
	}
	return fmt.Sprintf("当前=%d 利用率=%.0f%% 目标=%.0f%% 比例=%.2f %d×%.2f=%.1f ceil=%d -> %d %s",
		current, utilPct, targetPct, ratio, current, ratio, raw, want, clamped, note)
}

// VPA：拿一段时间内的 CPU 样本排序，按近邻秩取分位（P50 下限、P90 目标、P95 上限）。
// 真实 VPA 用的是带衰减的直方图，这里只演示“为什么是分位而不是平均值”。
func nearestRank(sorted []float64, p float64) float64 {
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	return sorted[idx]
}

func vpaRecommend(samples []float64) (lower, target, upper float64) {
	cp := append([]float64(nil), samples...)
	sort.Float64s(cp)
	return nearestRank(cp, 0.50), nearestRank(cp, 0.90), nearestRank(cp, 0.95)
}

// cluster-autoscaler：先看现有节点还剩多少可分配 CPU，装不下的 Pod 才需要加节点。
func nodesNeeded(pending []int, freeByNode []int, allocatable int) (added int, reason string) {
	need := 0
	for _, m := range pending {
		need += m
	}
	free := 0
	for _, f := range freeByNode {
		free += f
	}
	if need <= free {
		return 0, fmt.Sprintf("待调度=%dm 现有余量=%dm -> 装得下，不加节点", need, free)
	}
	left := need - free
	perNode := allocatable
	added = (left + perNode - 1) / perNode
	return added, fmt.Sprintf("待调度=%dm 现有余量=%dm 剩余=%dm 每节点可分配=%dm -> 新增 %d 台",
		need, free, left, perNode, added)
}

func main() {
	fmt.Println("—— HPA：副本数随 CPU 利用率变化 ——")
	fmt.Println(hpaDesired(1, 220, 50, 1, 4)) // 与生产版实测同一组数
	fmt.Println(hpaDesired(4, 30, 50, 1, 4))
	fmt.Println(hpaDesired(3, 52, 50, 1, 4))

	fmt.Println("—— VPA：用分位抵抗尖峰，另一组 CPU 样本（单位 m）——")
	samples := []float64{5, 6, 7, 8, 9, 10, 12, 14, 16, 90}
	lo, mid, hi := vpaRecommend(samples)
	fmt.Printf("样本=%v -> 下限(P50)=%.0fm 目标(P90)=%.0fm 上限(P95)=%.0fm\n", samples, lo, mid, hi)

	fmt.Println("—— cluster-autoscaler：HPA 加了 Pod，节点装不下时谁来加机器 ——")
	added, reason := nodesNeeded([]int{300, 300, 200}, []int{100, 600}, 800)
	fmt.Println(reason, "=> 加节点数", added)
	added, reason = nodesNeeded([]int{200}, []int{500}, 800)
	fmt.Println(reason, "=> 加节点数", added)
	for _, used := range []int{200, 500} {
		if float64(used)/800 < 0.5 {
			fmt.Printf("节点已用=%dm / 可分配=800m = %.0f%% < 50%% -> 空闲候选，持续 10 分钟才缩容\n", used, float64(used)/8)
		}
	}
}
