package main

import "fmt"

// 三笔账只用整数：每秒字节数、每次固定成本、每种页大小覆盖的字节数都写死，
// 两端 Go 版本不同也不会因浮点格式产生差异。
func main() {
	type bill struct {
		name string
		ops  int
		us   int // 每次操作的固定成本，微秒
	}
	for _, b := range []bill{{"small-io", 50000, 5}, {"seq-read", 1, 5}} {
		total := b.ops * b.us
		// 1000 毫秒 = 1,000,000 微秒；core_milli 是占用一个核的千分比。
		fmt.Printf("exit=%s ops=%d cost_us=%d total_us=%d core_milli=%d\n",
			b.name, b.ops, b.us, total, total/1000)
	}

	const bytesPerSec = 1_000_000_000 / 8 // 1 Gbps
	const overhead = 20                  // 前导码 + 帧间隙，字节
	ppsBig := bytesPerSec / (1470 + overhead)
	ppsSmall := bytesPerSec / (64 + overhead)
	fmt.Printf("pps=big bytes=%d pps=%d\n", 1470+overhead, ppsBig)
	fmt.Printf("pps=small bytes=%d pps=%d\n", 64+overhead, ppsSmall)
	fmt.Printf("pps=ratio=%d\n", ppsSmall/ppsBig)

	const workset = 1 << 30 // 1 GiB 工作集
	e4k := workset / 4096
	e2m := workset / (2 << 20)
	e1g := workset / (1 << 30)
	fmt.Printf("tlb=workset=%d entries_4k=%d entries_2m=%d entries_1g=%d shrink=%d\n",
		workset, e4k, e2m, e1g, e4k/e2m)
	fmt.Printf("steal=per_100ms_ms=%d\n", 15)
}
