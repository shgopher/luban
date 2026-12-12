package main

import "fmt"

type module struct {
	name  string
	reps  int     // 这个模块需要几个副本
	cpu   float64 // 每个副本要几核
	memGB float64 // 每个副本要几 GB 内存
}

func main() {
	ms := []module{
		{"web", 10, 0.5, 1},
		{"batch", 2, 4, 8},
		{"admin", 2, 0.2, 0.5},
	}

	// 单体：副本数取所有模块里最大的，单副本规格取所有模块之和
	maxRep, cpuPer, memPer := 0, 0.0, 0.0
	for _, m := range ms {
		if m.reps > maxRep {
			maxRep = m.reps
		}
		cpuPer += m.cpu
		memPer += m.memGB
	}

	// 拆开：每个模块按自己的副本数和规格算
	needCPU, needMem := 0.0, 0.0
	for _, m := range ms {
		needCPU += float64(m.reps) * m.cpu
		needMem += float64(m.reps) * m.memGB
	}

	totalCPU, totalMem := float64(maxRep)*cpuPer, float64(maxRep)*memPer
	fmt.Printf("单体 %d 副本 × %.1f 核 / %.1f GB = %.1f 核 / %.1f GB\n",
		maxRep, cpuPer, memPer, totalCPU, totalMem)
	fmt.Printf("拆开 %.1f 核 / %.1f GB\n", needCPU, needMem)
	fmt.Printf("浪费 CPU %.1f 倍、内存 %.1f 倍（多 %.1f 核）\n",
		totalCPU/needCPU, totalMem/needMem, totalCPU-needCPU)
}
