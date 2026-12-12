package main

// concurrency.go —— 同一份负载，单实例并发度改动后：实例数、延迟、成本的走向。
//
// 场景：目标 QPS 5000；单请求 = CPU 50ms + 等待 150ms。
//   IO 型函数：等待期间可以让出，c 个请求真正并行 → 单实例吞吐 ≈ c / 0.2
//   CPU 型函数：计算不能并行，c 个请求排队 → 单实例吞吐 ≈ 1 / 0.2（与 c 无关），延迟 ×c
// 实例数 = ceil(目标QPS / 单实例吞吐)；成本与实例数成正比（同规格）。
//
// 这里用 Go 复刻书中口径：Go 是本书默认语言，读者只需 go run . 即可复现。
import (
	"fmt"
	"math"
)

const (
	qps     = 5000.0
	cpuSec  = 0.05
	waitSec = 0.15
)

// ceilDiv 是向上取整：不足一份也占一份实例，所以 5000/50 = 100 要往大里凑。
func ceilDiv(a, b float64) int { return int(math.Ceil(a / b)) }

func main() {
	service := cpuSec + waitSec // 单请求墙钟时间（串行时）
	fmt.Printf("%6s%12s%10s%13s%11s\n", "并发度", "IO型实例数", "IO型延迟", "CPU型实例数", "CPU型延迟")
	for _, c := range []int{1, 2, 5, 10, 20} {
		ioThr := float64(c) / service // 等待可重叠：c 个请求并行推进
		ioInst := ceilDiv(qps, ioThr)
		cpuThr := 1.0 / service // 计算排队：单实例吞吐与 c 无关，c 只把墙钟拉长
		cpuInst := ceilDiv(qps, cpuThr)
		fmt.Printf("%6d%12d%8.0fms%13d%9.0fms\n",
			c, ioInst, service*1000, cpuInst, float64(c)*service*1000)
	}
	fmt.Println()
	fmt.Println("IO 型：并发度 1→10，实例数 1000→100（省 10 倍），延迟不变")
	fmt.Println("CPU 型：并发度 1→10，实例数 1000（不变），延迟 200ms→2000ms")
}
