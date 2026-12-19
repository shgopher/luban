// 原理版一：动态批处理的容量与尾延迟（解析模型，不依赖任何服务）。
// 到达率 2000 req/s；单批耗时 service = base + per_item * batch；
// 单请求在系统里的耗时 latency = 攒批窗口 window + service。
package main

import "fmt"

const (
	offeredRPS = 2000.0 // 到达率：每秒来 2000 个请求
	baseMS     = 5.0    // 每批固定开销：调度、内核启动
	perItemMS  = 0.1    // 每多一条数据的边际开销
	windowMS   = 5.0    // 攒批窗口：最多等 5ms 凑一批
)

func main() {
	fmt.Println("=== 动态批处理的容量与尾延迟（解析模型，offered=2000 req/s）===")
	fmt.Printf("%-6s %-10s %-12s %-10s %-9s %-10s %s\n",
		"batch", "service(ms)", "latency(ms)", "capacity/s", "util", "queue(ms)", "p99(ms) stable")

	for _, b := range []int{1, 8, 16, 32, 64} {
		service := baseMS + perItemMS*float64(b)
		latency := windowMS + service
		// 一个服务进程每秒能处理多少批 × 每批多少条 = 容量
		capacity := float64(b) / (latency / 1000.0)
		// 利用率 ρ = 到达率 / 容量；ρ ≥ 1 时队列无界增长，稳态不存在
		util := offeredRPS / capacity
		queue, p99 := 0.0, 0.0
		stable := "unstable"
		if util < 1 {
			// M/M/1 粗估：平均排队 ≈ ρ/(1-ρ) × 单批耗时；p99 ≈ latency + 3×平均排队
			queue = util / (1 - util) * service
			p99 = latency + 3*queue
			stable = "stable"
		}
		fmt.Printf("%-6d %-10.1f %-12.1f %-10.0f %-9.2f %-10.1f %-10.1f %s\n",
			b, service, latency, capacity, util, queue, p99, stable)
	}

	fmt.Println("\n=== 结论 ===")
	fmt.Println("batch 从 8 加到 32：容量 741/s → 2424/s，但 2000/s 下只有 batch ≥ 32 才稳定；")
	fmt.Println("batch 32 的 p99 估算约 129ms；batch 64 把利用率降到 0.51，p99 回落到约 52ms。")
	fmt.Println("代价是显存与首包延迟：批越大，单批耗时和攒批等待都越长，显存里同时放的数据也越多。")
}