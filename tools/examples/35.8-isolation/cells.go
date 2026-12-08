package main

import "fmt"

// ---------- ④ 集群 / 单元级隔离 ----------

const (
	totalUsers  = 1_000_000 // 100 万用户
	cellCount   = 4         // 4 个单元
	cellPeakQPS = 20_000    // 每个单元按峰值 2 万 QPS 预留
	globalPeak  = 60_000    // 单集群的真实峰值 6 万 QPS
)

func runCells() {
	counts := make([]int, cellCount)
	for uid := 0; uid < totalUsers; uid++ {
		counts[uid%cellCount]++ // 同一用户永远落同一个单元
	}

	fmt.Printf("场景：%d 万用户，%d 个单元，按 userID 取模路由\n", totalUsers/10000, cellCount)
	fmt.Printf("单元用户数：%d / %d / %d / %d\n\n", counts[0], counts[1], counts[2], counts[3])

	// 单元 2 整体故障
	affected := counts[2]
	fmt.Printf("单元 2 故障：受影响 %d 人（%.1f%%），其余 %d 人不受影响\n",
		affected, 100*float64(affected)/totalUsers, totalUsers-affected)
	fmt.Printf("单集群一次控制面故障：受影响 %d 人（100.0%%）\n\n", totalUsers)

	// 容量代价：每个单元都要按自己的峰值预留，但峰值不同时到
	provisioned := cellCount * cellPeakQPS
	frag := 100*float64(provisioned)/float64(globalPeak) - 100
	fmt.Printf("容量：%d 个单元 × %d = %d QPS 预留；单集群按峰值 %d 备 → 多备 %.1f%%\n",
		cellCount, cellPeakQPS, provisioned, globalPeak, frag)
}
