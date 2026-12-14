// 21.11 原理版：租约的成本、安全余量、双端等待、暂停恢复与 fencing。
// 纯 Go，不依赖任何中间件；固定输入，输出可逐字复跑。
package main

import "fmt"

const fixedCostMs = 50.0 // NTP step / 调度延迟的保守固定开销；不是实测值

// 持租方是否仍可动手：墙钟到达 t0+T-ε 之前才合法，ε 含漂移余量与固定开销。
func valid(now, t0, ttl, epsMs, ppm float64) bool {
	deadline := t0 + ttl - (epsMs+ttl*ppm/1e3)/1e3
	return now < deadline
}

func main() {
	fmt.Println("=== A 成本：强一致读每次确认 vs 租约读每 T 秒确认 ===")
	fmt.Println("| 读 QPS | 租约 T | quorum 读额外往返/秒 | 租约读额外往返/秒 | 降幅 |")
	fmt.Println("|---|---|---|---|---|")
	for _, qps := range []float64{100, 1000, 10000} {
		for _, t := range []float64{1, 5, 10} {
			fmt.Printf("| %.0f | %.0fs | %.0f | %.2f | %.0f× |\n", qps, t, qps, 1/t, qps*t)
		}
	}

	fmt.Println("\n=== B 漂移余量：T × ρ（ρ 为两端合计漂移率，ppm）===")
	fmt.Println("| 租约 T | ρ=10ppm | ρ=100ppm | ρ=1000ppm |")
	fmt.Println("|---|---|---|---|")
	for _, t := range []float64{1, 5, 10, 30} {
		fmt.Printf("| %.0fs |", t)
		for _, ppm := range []float64{10, 100, 1000} {
			fmt.Printf(" %.2fms |", t*ppm/1e3)
		}
		fmt.Println()
	}

	fmt.Println("\n=== C 可用租约：扣掉漂移余量与 50ms 固定开销（ρ=100ppm）===")
	fmt.Println("| 名义 T | 漂移余量 | 固定开销 | 可用租约 | 相对损失 |")
	fmt.Println("|---|---|---|---|---|")
	for _, t := range []float64{1, 5, 10, 30} {
		margin := t * 100 / 1e3
		usable := t*1e3 - margin - fixedCostMs
		fmt.Printf("| %.0fs | %.2fms | %.0fms | %.1fms | %.1f%% |\n",
			t, margin, fixedCostMs, usable, (1-usable/(t*1e3))*100)
	}

	fmt.Println("\n=== D 双端等待：T=10s，ε=50ms+漂移1ms ===")
	grantAt := 10.0                       // 授租方最早授新时刻
	stopAt := grantAt - (50+10*100/1e3)/1e3
	fmt.Printf("授租方最早授新: %.3fs；持租方最晚停手: %.3fs；安全空档: %.1fms → 不重叠\n",
		grantAt, stopAt, (grantAt-stopAt)*1e3)
	fmt.Printf("若持租方停手晚 2ms：重叠 %.1fms → 两份授权同时生效\n", 2.0)

	fmt.Println("\n=== E GC 暂停 12s：T=10s，暂停从第 2s 开始 ===")
	now := 2.0 + 12.0
	cachedBool := true // 错误实现：授予时缓存的 isLeader
	fmt.Printf("缓存 bool 判定=%v（错）；每次用表判定=%v（对）\n",
		cachedBool, valid(now, 0, 10, fixedCostMs, 100))

	fmt.Println("\n=== F fencing：旧持租方的令牌已作废 ===")
	oldRev, newRev := int64(7), int64(9)
	fmt.Printf("旧令牌 rev=%d，当前 rev=%d；比较 rev 相等再写 → 旧=%v，新=%v\n",
		oldRev, newRev, oldRev == newRev, newRev == newRev)
}
