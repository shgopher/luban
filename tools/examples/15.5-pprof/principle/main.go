package main

import "fmt"

// 一次请求的时间线，用 10ms 刻度记：每个 tick 是采样器看一眼时，CPU 上正在跑的函数。
// 整数刻度代替真实 sleep，输出才能逐字复跑；生产版换成真实 pprof 采样。
var ticks = []string{
	"handle", "sha256.block", "sha256.block", "handle", "dbWait",
	"dbWait", "dbWait", "sha256.block", "sha256.block", "mallocgc",
}

func main() {
	cpu := map[string]int{}
	on := 0
	for _, t := range ticks {
		if t != "dbWait" { // CPU profile 只统计此刻在 CPU 上跑的栈
			cpu[t]++
			on++
		}
	}
	fmt.Printf("10 tick @100Hz=100ms: on-CPU=%d off-CPU=%d\n", on, len(ticks)-on)
	// 三次等 DB 的 tick 不在 CPU 上，所以 dbWait 在 CPU profile 里一个样本都没有。
	fmt.Printf("flat: sha256.block=%d handle=%d mallocgc=%d dbWait=%d\n",
		cpu["sha256.block"], cpu["handle"], cpu["mallocgc"], cpu["dbWait"])
	// handle 调 hotHash，hotHash 再调 sha256.block；hotHash 被内联，自己没有样本。
	fmt.Printf("cum:  handle=%d hotHash=%d\n",
		cpu["handle"]+cpu["sha256.block"]+cpu["mallocgc"], cpu["sha256.block"])
	// 分配 1000 次 ×1KB 是流量；只有 3 个对象还活着，是库存。
	fmt.Printf("heap: alloc_space=%dKB inuse_space=%dKB\n", 1000*1, 3*1)
	// 三次 off-CPU 等待 10/20/30ms；两次临界区各 40ms，等待记在释放锁的栈上。
	fmt.Printf("block: 10+20+30=%dms mutex: Unlock 栈记 %dms\n", 10+20+30, 40+40)
}
