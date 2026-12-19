package main

import "fmt"

const (
	paramsGB  = 1.0   // 梯度/参数总量（GB）
	latencyMS = 0.01  // 单跳延迟（ms）
	computeMS = 100.0 // 单卡计算时间（ms）
)

// ringAllReduce 模拟 N 个 rank 对长度为 P 的向量做 ring all-reduce（求和）。
// 要求 len(vector) 能均分成 N 块；每一步都是“先全部发送，再全部接收并累加”，
// 用 next 拷贝模拟同时收发，避免把本轮刚改过的值又读出来。
func ringAllReduce(init [][]int, trace bool) [][]int {
	n := len(init)
	p := len(init[0])
	cs := p / n
	buf := make([][]int, n)
	for r := range init {
		buf[r] = append([]int(nil), init[r]...)
	}
	if trace {
		fmt.Println("=== 1. ring all-reduce 手算：4 个 rank，每 rank 4 个梯度值 ===")
		fmt.Println("初始状态：")
		for r := 0; r < n; r++ {
			fmt.Printf("  rank%d: %v\n", r, buf[r])
		}
	}
	// 第一阶段 reduce-scatter：N-1 步。
	// 第 step 步，rank r 把块 (r-step) mod N 发给下一个 rank，收到上一个 rank 发来的块并累加。
	for step := 0; step < n-1; step++ {
		next := make([][]int, n)
		for r := range buf {
			next[r] = append([]int(nil), buf[r]...)
		}
		if trace {
			fmt.Printf("-- reduce-scatter 第 %d 步 --\n", step+1)
		}
		for r := 0; r < n; r++ {
			sendChunk := (r - step + n) % n
			recvFrom := (r - 1 + n) % n
			recvChunk := (recvFrom - step + n) % n
			for k := 0; k < cs; k++ {
				next[r][recvChunk*cs+k] = buf[r][recvChunk*cs+k] + buf[recvFrom][recvChunk*cs+k]
			}
			if trace {
				fmt.Printf("  step%d rank%d send c%d(%v)->r%d, recv c%d(%v)<-r%d => %v\n",
					step+1, r, sendChunk, buf[r][sendChunk*cs:(sendChunk+1)*cs], (r+1)%n,
					recvChunk, buf[recvFrom][recvChunk*cs:(recvChunk+1)*cs], recvFrom, next[r])
			}
		}
		buf = next
	}
	// 此时 rank r 手里已经完全归约好的块是 (r+1) mod N。
	// 第二阶段 all-gather：N-1 步，每步把完整的块继续传给下一个 rank，直到每个 rank 都有全部块。
	for step := 0; step < n-1; step++ {
		next := make([][]int, n)
		for r := range buf {
			next[r] = append([]int(nil), buf[r]...)
		}
		if trace {
			fmt.Printf("-- all-gather 第 %d 步 --\n", step+1)
		}
		for r := 0; r < n; r++ {
			sendChunk := (r + 1 - step + 2*n) % n
			recvFrom := (r - 1 + n) % n
			recvChunk := (r - step + 2*n) % n
			copy(next[r][recvChunk*cs:(recvChunk+1)*cs], buf[recvFrom][recvChunk*cs:(recvChunk+1)*cs])
			if trace {
				fmt.Printf("  step%d rank%d send c%d(%v)->r%d, recv c%d(%v)<-r%d => %v\n",
					step+1, r, sendChunk, buf[r][sendChunk*cs:(sendChunk+1)*cs], (r+1)%n,
					recvChunk, buf[recvFrom][recvChunk*cs:(recvChunk+1)*cs], recvFrom, next[r])
			}
		}
		buf = next
	}
	return buf
}

// ringMS 估算一次 ring all-reduce 的耗时：带宽项 + 延迟项。
// 带宽项 = 2(N-1)/N × P / B；延迟项 = 2(N-1) × 单跳延迟。
func ringMS(n int, bwGBs float64) float64 {
	if n <= 1 {
		return 0
	}
	bytesPerRank := 2 * float64(n-1) * (paramsGB / float64(n))
	return bytesPerRank/bwGBs*1000 + 2*float64(n-1)*latencyMS
}

func scalingTable() {
	fmt.Println("\n=== 2. 数据并行扩展效率：1GB 梯度、单卡计算 100ms ===")
	for _, bw := range []float64{10.0, 2.0} {
		fmt.Printf("\n-- 带宽 %.0f GB/s --\n", bw)
		fmt.Printf("%-6s %-10s %-10s %-9s %-8s %s\n", "GPUs", "ring(ms)", "step(ms)", "speedup", "eff(%)", "bottleneck")
		for _, n := range []int{1, 8, 64, 512} {
			ring := ringMS(n, bw)
			step := computeMS + ring
			speedup := float64(n) * computeMS / step
			eff := speedup / float64(n) * 100
			bottleneck := "compute"
			if ring > computeMS {
				bottleneck = "comm"
			}
			fmt.Printf("%-6d %-10.1f %-10.1f %-9.2f %-8.1f %s\n", n, ring, step, speedup, eff, bottleneck)
		}
	}
	lower := 2 * paramsGB / 10.0 * 1000
	fmt.Printf("\nring 通信量下界 2P/B = %.1f ms（与 N 无关）；单卡计算 %.0fms 时效率上限 = %.0f/(%.0f+%.0f) = %.1f%%\n",
		lower, computeMS, computeMS, computeMS, lower, 100*computeMS/(computeMS+lower))
}

func zeroReport(modelB float64, world int) {
	base := 16.0 // 2(fp16 权重)+2(fp16 梯度)+4(fp32 主权重)+4(Adam m)+4(Adam v)
	s1 := 2 + 2 + 12/float64(world)
	s2 := 2 + 2/float64(world) + 12/float64(world)
	s3 := base / float64(world)
	fmt.Printf("\n=== 3. ZeRO 显存账：%gB 参数，%d 卡，Adam 混合精度 %.0f 字节/参数 ===\n", modelB, world, base)
	fmt.Printf("baseline : %7.1f GB/卡  (%.2f 字节/参数)\n", modelB*base, base)
	fmt.Printf("ZeRO-1   : %7.1f GB/卡  (%.2f 字节/参数, 省 %.2fx)\n", modelB*s1, s1, base/s1)
	fmt.Printf("ZeRO-2   : %7.1f GB/卡  (%.2f 字节/参数, 省 %.2fx)\n", modelB*s2, s2, base/s2)
	fmt.Printf("ZeRO-3   : %7.1f GB/卡  (%.2f 字节/参数, 省 %.2fx)\n", modelB*s3, s3, base/s3)
	fmt.Println("（不计激活显存；4x/8x/Nx 是 N 很大时的上限，8 卡实际节省见括号）")
}

func pipelineGrid(stages, micros int) [][]string {
	total := 2 * (micros + stages - 1)
	grid := make([][]string, stages)
	for s := 0; s < stages; s++ {
		grid[s] = make([]string, total)
		for t := range grid[s] {
			grid[s][t] = "  ."
		}
		for m := 0; m < micros; m++ {
			grid[s][s+m] = fmt.Sprintf(" F%d", m)
			b := (micros + stages - 1) + (stages - 1 - s) + (micros - 1 - m)
			grid[s][b] = fmt.Sprintf(" B%d", m)
		}
	}
	return grid
}

func pipelineReport() {
	fmt.Println("\n=== 4. 流水并行气泡：GPipe 调度（F=前向，B=反向，.=空闲）===")
	const stages, micros = 4, 4
	grid := pipelineGrid(stages, micros)
	total := len(grid[0])
	fmt.Printf("stages=%d micro_batches=%d（每个格 1 个时间单位）\n", stages, micros)
	fmt.Printf("t        ")
	for t := 0; t < total; t++ {
		fmt.Printf("%3d", t)
	}
	fmt.Println()
	for s := 0; s < stages; s++ {
		fmt.Printf("stage%d  ", s)
		for _, c := range grid[s] {
			fmt.Printf("%3s", c)
		}
		fmt.Println()
	}
	idle, active := 0, 0
	for s := 0; s < stages; s++ {
		for _, c := range grid[s] {
			if c == "  ." {
				idle++
			} else {
				active++
			}
		}
	}
	slots := stages * total
	fmt.Printf("实测：active=%d idle=%d total_slots=%d bubble=%.1f%%；公式 (S-1)/(M+S-1)=%d/%d=%.1f%%\n",
		active, idle, slots, 100*float64(idle)/float64(slots), stages-1, micros+stages-1,
		100*float64(stages-1)/float64(micros+stages-1))
	fmt.Printf("%-8s %-14s %-10s %s\n", "stages", "micro_batches", "bubble", "formula")
	for _, cfg := range [][2]int{{4, 4}, {8, 8}, {8, 32}, {8, 64}} {
		s, m := cfg[0], cfg[1]
		fmt.Printf("%-8d %-14d %-9.1f%% %d/%d\n", s, m,
			100*float64(s-1)/float64(m+s-1), s-1, m+s-1)
	}
	fmt.Println("提示：压到 10% 以下需要 M=64（8 stage 时 7/71=9.9%）")
}

func main() {
	init := [][]int{
		{1, 2, 3, 4},
		{5, 6, 7, 8},
		{9, 10, 11, 12},
		{13, 14, 15, 16},
	}
	out := ringAllReduce(init, true)
	sum := make([]int, len(init[0]))
	for _, row := range init {
		for j, v := range row {
			sum[j] += v
		}
	}
	fmt.Println("-- 最终结果 --")
	allSame := true
	for r, row := range out {
		fmt.Printf("  rank%d: %v\n", r, row)
		for j := range row {
			if row[j] != sum[j] {
				allSame = false
			}
		}
	}
	fmt.Printf("直接逐元素求和: %v；所有 rank 与直接求和一致: %v\n", sum, allSame)

	scalingTable()
	zeroReport(7, 8)
	pipelineReport()
}