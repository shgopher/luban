package main

import "fmt"

// 检测的误判账：单次探测误报率 p、连续 failN 次才判死，
// 那么一次“判决窗口”误判的概率是 p^failN；一天有多少个窗口，
// 就能算出一天会误切多少次。周期越短，窗口越多，误判越多。
const dayMs = 24 * 60 * 60 * 1000

func runDetect() {
	periods := []int64{100, 500, 1000, 5000}
	fmt.Println("场景：单次探测误报率 p（网络抖动 / GC 停顿 / 瞬时超时），连续 3 次失败才判死")
	fmt.Println()
	fmt.Printf("%-12s %-10s %-14s %-16s %s\n", "探测周期", "p=1% 误判/天", "p=5% 误判/天", "p=1% 检测耗时", "p=5% 检测耗时")
	for _, period := range periods {
		windows := float64(dayMs / period)
		p1 := windows * 0.01 * 0.01 * 0.01
		p5 := windows * 0.05 * 0.05 * 0.05
		fmt.Printf("%-12s %-14.2f %-16.1f %-16s %s\n",
			fmt.Sprintf("%dms", period), p1, p5,
			fmt.Sprintf("%dms", period*3), fmt.Sprintf("%dms", period*3))
	}
	fmt.Println("\n读数：周期从 5s 缩到 100ms，检测从 15s 缩到 300ms，但一天的判决窗口从")
	fmt.Println("1.7 万个涨到 86.4 万个，同样的误报率下误切次数涨 50 倍。")
	fmt.Println("p=5%、100ms 周期时，一天会误切约 108 次——比大多数真故障还频繁。")
}
