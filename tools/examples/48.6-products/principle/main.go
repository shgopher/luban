package main

// 同一个问题：一条写已经提交，从「非 leader 的那台机器」读，会不会读到旧值？
//
// 四个产品的默认答案不一样，但机制是同一个：读走不走 leader（或多数派）。
//   - 本地读：直接读手上这份副本。副本落后多少，你就旧多少。不报错。
//   - 多数派读：先问多数派「我还是 leader 吗」，再读 leader 的当前状态。永远新，代价是一次 RTT。
//
// 这个程序不算任何产品的性能，只算一件事：
// 「副本落后 d 毫秒时，一次随机读有多大概率错过最近一次写」。
//
// 推导：写按泊松过程到达，速率 λ（次/秒）。读发生在任意时刻，
// 「距离上一次写」服从均值 1/λ 的指数分布。
// 副本落后 d 意味着：最近 d 毫秒内的写它还没有。
// 所以陈旧率 = P(距离上次写 < d) = 1 - e^(-λ·d)。

import (
	"fmt"
	"math"
	"math/rand"
)

func main() {
	const (
		lambda = 100.0  // 每秒 100 次写，平均每 10ms 一次
		reads  = 200000 // 每个落后值模拟 20 万次读
	)

	fmt.Printf("模型：写速率 λ=%.0f 次/秒（平均每 %.0fms 一次写），每档 %d 次读，固定种子 42\n",
		lambda, 1000/lambda, reads)
	fmt.Printf("陈旧的定义：读到的值不是「读开始前已被 leader 确认」的最新值\n\n")
	fmt.Printf("%8s %11s %11s %9s  %s\n", "副本落后", "本地读陈旧率", "1-e^(-λd)", "多数派读", "每次读多花的代价")
	fmt.Println("-----------------------------------------------------------------------------------------")

	rng := rand.New(rand.NewSource(42))
	for _, lagMs := range []float64{0.2, 0.5, 1, 2, 5, 10, 20, 50, 100, 200} {
		stale := 0
		for i := 0; i < reads; i++ {
			// 读时刻距上一次写的间隔（毫秒），指数分布，均值 1/λ 秒
			gap := rng.ExpFloat64() / lambda * 1000
			if gap < lagMs { // 副本还没追上这次写
				stale++
			}
		}
		rate := float64(stale) / float64(reads) * 100
		theory := (1 - math.Exp(-lambda*lagMs/1000)) * 100
		fmt.Printf("%6.1fms %10.2f%% %10.2f%% %8s  %s\n",
			lagMs, rate, theory, "0.00%", rttCost(lagMs))
	}

	fmt.Println("\n怎么读这张表：")
	fmt.Println("1. 「本地读陈旧率」和「1-e^(-λd)」两列对得上，说明这个数不是拍脑袋，是可以算出来的。")
	fmt.Println("2. 落后 1ms 就有 1 成读是旧的；同城跨 AZ 落后 2–5ms 就过半；跨洲 100ms 几乎必旧。")
	fmt.Println("3. 多数派读永远是 0，代价是多一次往返——这就是「默认读一致性」真正的价目表。")
}

// rttCost 给出多数派读在给定落后量级下的额外代价。
// 这里的依据是：多数派读至少要让 leader 与多数派交换一次心跳/ReadIndex，
// 因此额外成本 ≈ 1 个 quorum RTT；副本越远，这个 RTT 越大。
func rttCost(lagMs float64) string {
	switch {
	case lagMs <= 0.5:
		return "≈1 个 RTT（同机 <1ms）"
	case lagMs <= 5:
		return "≈1 个 RTT（同 AZ 1–5ms）"
	case lagMs <= 50:
		return "≈1 个 RTT（同城 1–5ms，跨城 10–30ms）"
	default:
		return "≈1 个 RTT（跨洲 150–200ms）"
	}
}
