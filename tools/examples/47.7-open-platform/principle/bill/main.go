package main

// 阶梯计费 + Webhook 重试时间表：只用标准库，一张纸就能手算核对。
// 账单价目在这里只是算术；真实单价和计量口径在 meter 里从网关日志算出来。

import "fmt"

const (
	freeCalls = 1_000_000
	tier2Cap  = 10_000_000
	tier2Rate = 0.20 / 1000 // 每千次 0.20
	tier3Rate = 0.10 / 1000
)

// bill 按阶梯累加：免费额度内的记 0，超出部分按两档单价分段累加。
func bill(calls int) float64 {
	if calls <= freeCalls {
		return 0
	}
	cost := 0.0
	if calls <= tier2Cap {
		return float64(calls-freeCalls) * tier2Rate
	}
	cost += float64(tier2Cap-freeCalls) * tier2Rate
	cost += float64(calls-tier2Cap) * tier3Rate
	return cost
}

func main() {
	fmt.Println("=== 阶梯计费 ===")
	fmt.Printf("%-12s %-12s %s\n", "调用量", "账单", "单价（每千次）")
	for _, c := range []int{500_000, 2_000_000, 12_000_000, 50_000_000} {
		b := bill(c)
		unit := 0.0
		if c > 0 {
			unit = b / float64(c) * 1000
		}
		fmt.Printf("%-12d %-12.2f %.4f\n", c, b, unit)
	}

	fmt.Println("\n=== Webhook 重试时间表（指数退避 + 上限）===")
	delays := []int{1, 5, 30, 120, 600} // 秒
	cum := 0
	for i, d := range delays {
		cum += d
		fmt.Printf("第 %d 次重试：+%-4ds（累计 %4ds ≈ %.1f 分钟）\n", i+1, d, cum, float64(cum)/60)
	}
	fmt.Println("超过最后一次仍失败 → 进死信 + 告警，不能无限重试")

	fmt.Println("\n=== 配额与限流必须分开 ===")
	fmt.Println("配额：本月还能调多少次（计费口径，超了要提前通知）")
	fmt.Println("限流：每秒允许多少次（保护口径，超了返回 429 + Retry-After）")
}
