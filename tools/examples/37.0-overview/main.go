// 第 37 章概论的教学模型：把「加机器有没有用」变成三个能算的数。
// 这是三把尺子的最小演示，不是通用容量规划器；真实证据在各节的生产版（见 README）。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import "fmt"

// ---- 尺子一：整链吞吐 = 最慢那一层（37.7 定瓶颈）----
// 一条请求依次经过网关、应用、数据库；每层每秒最多处理 cap 个请求。
// 串行经过三层的系统，整链吞吐由最小的那个 cap 决定，这个最小层就是瓶颈。
func chainCapacity(gateway, app, db int) int {
	min := gateway
	if app < min {
		min = app
	}
	if db < min {
		min = db
	}
	return min
}

// ---- 尺子二：加速比上限 1/(1-p)（37.5 阿姆达尔定律）----
// p 是可并行占比，N 是机器数；串行那 (1-p) 无法被并行摊薄。
func speedup(p float64, n int) float64 {
	return 1.0 / ((1 - p) + p/float64(n))
}

// ---- 尺子三：拆不动的单点就是上限（37.9 单点与拆分）----
// singleCap 是必经单点每秒能处理的请求；otherCap 是其余各层已扩到的上限。
// 把单点拆成 shards 份后单点总容量变成 singleCap*shards，整链仍取两者最小。
func afterSplit(singleCap, otherCap, shards int) int {
	splitCap := singleCap * shards
	if otherCap < splitCap {
		return otherCap
	}
	return splitCap
}

func main() {
	fmt.Println("尺子一 定瓶颈：整链吞吐 = 三层里最小那层（单位：请求/秒）")
	fmt.Printf("  基线 网关500/应用100/数据10        → 整链 %d QPS\n", chainCapacity(500, 100, 10))
	fmt.Printf("  网关×10 应用×10 数据不变10         → 整链 %d QPS（没动）\n", chainCapacity(5000, 1000, 10))
	fmt.Printf("  只把数据扩到50                     → 整链 %d QPS（涨了）\n", chainCapacity(500, 100, 50))

	fmt.Println("尺子二 天花板：可并行占比 p=0.8，加速比上限 1/(1-p)=5.0")
	for _, n := range []int{1, 2, 4, 8} {
		fmt.Printf("  N=%d → 加速比 %.2f 倍\n", n, speedup(0.8, n))
	}
	fmt.Printf("  N→∞ → 上限 %.2f 倍\n", speedup(0.8, 1<<20))

	fmt.Println("尺子三 单点：必经单点100 QPS，其余各层已扩到1000 QPS")
	fmt.Printf("  不拆（1 份）   → 整链 %d QPS\n", afterSplit(100, 1000, 1))
	fmt.Printf("  拆成 2 份      → 整链 %d QPS\n", afterSplit(100, 1000, 2))
	fmt.Printf("  拆成 10 份     → 整链 %d QPS（瓶颈转移到其余层）\n", afterSplit(100, 1000, 10))
}
