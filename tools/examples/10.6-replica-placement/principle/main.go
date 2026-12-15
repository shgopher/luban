// 10.6 原理版：元数据内存账 + 三机架随机放置的三个概率。
// 只用手算公式，不依赖 Hadoop；精确数值 eq 完整仿真在 ../main.go。
package main

import "fmt"

func main() {
	const perObject = 150 // 一条元数据记录的经验量级（字节），不是实测值
	fmt.Println("== 元数据内存账：对象数 × 150B ÷ 1024³ ==")
	for _, n := range []int64{1_000_000, 10_000_000, 100_000_000} {
		gib := float64(n*perObject) / (1024 * 1024 * 1024)
		fmt.Printf("%10d 个对象 -> %.2f GiB\n", n, gib)
	}

	// 3 机架等大，3 副本各自独立随机选节点（允许重复）
	pSameRack := 3.0 * (1.0 / 3.0) * (1.0 / 3.0) * (1.0 / 3.0)
	pLost := pSameRack / 3             // 故障机架恰好是那个机架
	pDegraded := 3.0 * (2.0 / 9.0) / 3 // 故障后仅剩 1 份
	fmt.Printf("\n== 3 机架随机放置 ==\n")
	fmt.Printf("3 副本同机架 %.2f%%；机架故障丢数据 %.2f%%\n", pSameRack*100, pLost*100)
	fmt.Printf("故障后仅剩 1 份 %.2f%%；仍有 ≥2 份 %.2f%%\n", pDegraded*100, (1-pLost-pDegraded)*100)

	// 机架感知：先选 3 个不同机架，再在机架内选节点
	fmt.Printf("\n== 3 机架 + 机架感知 ==\n")
	fmt.Printf("3 副本同机架 0.00%%；机架故障丢数据 0.00%%；仍有 ≥2 份 100.00%%\n")
}
