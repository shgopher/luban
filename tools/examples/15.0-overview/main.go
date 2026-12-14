// 第 15 章概论的五笔整数账：每笔都只用标准库、不用随机数、不取系统时间，
// 输入写死在代码里，go run 即可复跑，本机与远程逐字一致。
package main

import "fmt"

func main() {
	// 账 1（调度）：镜像按宿主机核数给 P=16，容器 CPU 配额只有 2 核。
	p, quota := 16, 2
	fmt.Printf("[1] 调度：GOMAXPROCS=%d, cgroup CPU 配额=%d 核, 错配=%d 倍（16 个 P 抢 2 核额度）\n", p, quota, p/quota)

	// 账 2（栈）：新 G 最小栈 2048B，不够翻倍；1MB 上限内从 2KB 翻到 1MB。
	stack, capBytes, grows := 2048, 1024*1024, 0
	for stack < capBytes {
		stack *= 2
		grows++
	}
	fmt.Printf("[2] 栈：起点 2048B，翻倍到 %dB 需 %d 次扩容（64 位上限约 1GB 另算）\n", stack, grows)

	// 账 3（分配）：返回 *Point 每次 1 次分配 16B；1024 元素切片，预分配 2 次、从 nil 扩容 13 次。
	perEscapeAlloc, perEscapeBytes := 1, 16
	prealloc, appendGrow := 2, 13
	fmt.Printf("[3] 分配：逃逸返回指针 %d 次/%dB；1024 元素预分配 %d 次 vs 从 nil 扩容 %d 次（差 %d 次）\n",
		perEscapeAlloc, perEscapeBytes, prealloc, appendGrow, appendGrow-prealloc)

	// 账 4（GC）：存活堆 8MiB + 根 2MiB；目标堆 = 存活 + (存活+根)*GOGC/100。
	const MiB = 1024 * 1024
	live, roots := 8*MiB, 2*MiB
	for _, gogc := range []int{50, 100, 200} {
		goal := live + (live+roots)*gogc/100
		fmt.Printf("[4] GC：GOGC=%d, 存活=8MiB 根=2MiB, 目标堆=%dMiB\n", gogc, goal/MiB)
	}

	// 账 5（采样）：100Hz 每 10ms 看一眼；30 秒约 3000 个样本。
	hz, seconds := 100, 30
	fmt.Printf("[5] 采样：%dHz 每 %dms 一眼, %d 秒约 %d 个样本；goroutine 等 IO 时不在 CPU 上，采不到\n",
		hz, 1000/hz, seconds, hz*seconds)
}
