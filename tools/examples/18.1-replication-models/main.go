package main

import "fmt"

// 三笔账都只用到整数和条件判断：数字算出来是什么，正文就写什么。
func main() {
	// 单主异步：主已提交、还没送到从的写，切换窗口内全丢。
	qps, switchSec := 200, 30
	fmt.Printf("A 单主异步: %d QPS x %ds = %d 个已提交写可能丢\n",
		qps, switchSec, qps*switchSec)

	// 多主同 key：冲突机会 ≈ 两地写速率的乘积 × 单向延迟（秒）。
	rate, delayMS := 10, 15
	fmt.Printf("B 多主同 key: %d x %d x %.3f = %.1f 次/秒 (两地各 %d 次/秒, 单向延迟 %dms)\n",
		rate, rate, float64(delayMS)/1000, float64(rate*rate*delayMS)/1000, rate, delayMS)

	// 无主读写 quorum：枚举 N=3..7 的全部 (W,R)，统计 W+R>N 的组数，
	// 以及其中允许两次成功写落在完全不相交副本上的组数（条件 2W<=N）。
	total, disjoint := 0, 0
	for n := 3; n <= 7; n++ {
		for w := 1; w <= n; w++ {
			for r := 1; r <= n; r++ {
				if w+r <= n {
					continue
				}
				total++
				if 2*w <= n {
					disjoint++
				}
			}
		}
	}
	fmt.Printf("C 读写 quorum: N=3..7 共 %d 组 W+R>N, 其中 %d 组允许两次写落在不相交副本上\n",
		total, disjoint)
}
