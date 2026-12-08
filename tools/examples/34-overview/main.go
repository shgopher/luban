// 34 章概论：一个 1600 QPS 的小系统，按「先算清、再动手」走一遍。
// 所有参数都是整数毫秒，换机器结论不变；改参数可以重跑。
package main

import (
	"fmt"
	"math"
)

const (
	cpuMs      = 10.0 // 每个请求消耗 10ms CPU
	cores      = 4.0  // 单实例 4 核
	targetCPU  = 0.70 // 规划线：CPU 利用率不超过 70%
	poolConns  = 20.0 // 数据库侧连接数上限（共享，不随应用实例增加）
	poolHoldMs = 10.0 // 每个请求占用连接 10ms
)

func main() {
	fmt.Println("QPS   实例   CPU 利用率   连接池利用率   判断")

	var firstPool, lastPool, lastCPU float64
	for i, qps := range []float64{200, 400, 800, 1600, 2400} {
		// 按 70% 规划线反解需要几台：机器只能整台买，所以向上取整。
		instances := math.Ceil(qps * cpuMs / (cores * 1000 * targetCPU))
		cpuUtil := qps * cpuMs / (instances * cores * 1000)
		poolUtil := qps * poolHoldMs / (poolConns * 1000)

		verdict := "还有余量"
		switch {
		case poolUtil >= 1:
			verdict = "连接池过载：排队时间不再有上限"
		case poolUtil >= targetCPU:
			verdict = "连接池先到规划线（共享资源，加机器救不了）"
		case cpuUtil >= 0.65:
			verdict = "CPU 接近规划线"
		}
		fmt.Printf("%-6.0f%-6.0f%-12.1f%-14.1f%s\n", qps, instances, cpuUtil*100, poolUtil*100, verdict)
		if i == 0 {
			firstPool = poolUtil
		}
		lastPool, lastCPU = poolUtil, cpuUtil
	}

	fmt.Println()
	fmt.Printf("结论：CPU 始终压在 %.1f%%，连接池却从 %.0f%% 涨到 %.0f%%；\n", lastCPU*100, firstPool*100, lastPool*100)
	fmt.Println("      1600 QPS 之后，瓶颈是共享连接池，不是 CPU，加机器不再有效。")
}
