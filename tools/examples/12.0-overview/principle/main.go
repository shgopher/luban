// 12 章概论的原理版：五笔整数账，把五个概念各写成一组能复跑的数字。
// 只用标准库；输入写死在常量里；不联网、不取系统时间、不用随机数。
// 注释写「为什么这么算」，不解释 Go 语法。
package main

import "fmt"

func main() {
	// [1] 抽象：总量够不等于放得下。
	// 10 台机器各 10 核，每台用了 7 核、剩 3 核；任务要 8 核连续。
	const nodes = 10
	const coresPerNode = 10
	const usedPerNode = 7
	const needCores = 8
	total := nodes * coresPerNode
	freeTotal := nodes * (coresPerNode - usedPerNode)
	fit := 0
	for i := 0; i < nodes; i++ {
		if coresPerNode-usedPerNode >= needCores {
			fit++
		}
	}
	// 碎片整理：把 30 个空闲核集中到 3 台空机器，每台 10 核全空。
	packedNodes := freeTotal / coresPerNode
	fitPacked := 0
	for i := 0; i < packedNodes; i++ {
		if coresPerNode >= needCores {
			fitPacked++
		}
	}
	fmt.Printf("[1] 抽象：总量 %d 核，空闲 %d 核（%d%%），%d 核任务放得下 %d 台；整理后放得下 %d 台\n",
		total, freeTotal, freeTotal*100/total, needCores, fit, fitPacked)

	// [2] 三代决策：同一批 12 个任务，每代各多做多少个动作。
	// 单体串行：一次决策放一个，12 次决策，无冲突。
	// 两层 offer：发 12 次 offer，3 次因 framework 犹豫过期，重发 3 次 = 15 次。
	// 共享状态：12 个任务并发提交，4 次撞同一槽位，重试 4 次 = 16 次。
	const tasks = 12
	monoDecisions := tasks
	twoLevelOffers := tasks + 3
	sharedCommits := tasks + 4
	fmt.Printf("[2] 决策：%d 个任务——单体 %d 次决策；两层 %d 次 offer（过期 3）；共享 %d 次提交（冲突 4）\n",
		tasks, monoDecisions, twoLevelOffers, sharedCommits)

	// [3] 公平：主导份额把多维压成一维。集群 10 核 10G。
	// A 用 1 核 8G，B 用 8 核 1G。份额统一乘 10 取整数，避免小数。
	const capC, capM = 10, 10
	const aC, aM = 1, 8
	const bC, bM = 8, 1
	aCPU, aMem := aC*10/capC, aM*10/capM
	bCPU, bMem := bC*10/capC, bM*10/capM
	aDom, bDom := max2(aCPU, aMem), max2(bCPU, bMem)
	fmt.Printf("[3] 公平：按 CPU A=%d B=%d（误判 A 更闲）；按主导份额 A=%d B=%d（同等排队）\n",
		aCPU, bCPU, aDom, bDom)

	// [4] 抢占：8 个槽位被 8 个低优占满，2 个高优到达。
	// 不抢占：高优 0 个进场；配额内抢占：杀 2 个低优让位，损失其已跑的 192 拍。
	const slots = 8
	const highArrive = 2
	const ranTicks = 192
	noPreemptHigh, noPreemptLow := 0, slots
	preemptHigh := highArrive
	preemptLow := slots - highArrive
	lostTicks := highArrive * ranTicks
	fmt.Printf("[4] 抢占：不抢占 high %d/%d、low %d/%d；配额内抢占 high %d/%d、low %d/%d，损失 %d 拍\n",
		noPreemptHigh, highArrive, noPreemptLow, slots,
		preemptHigh, highArrive, preemptLow, slots, lostTicks)

	// [5] 控制面：同一时刻 12 个决策，三种形态的决策点数 / 单台宕机影响面 / 冲突次数。
	// 集中式：1 点串行，宕机 12 个决策全停，冲突 0。
	// 非集中式：12 点并发，宕机只影响 1 个，12 次提交有 3 次撞车。
	// 分片 3 片：3 点、每片 4 个串行，宕机影响 1 片 4 个，片间不撞车。
	const decisions = 12
	const shards = 3
	fmt.Printf("[5] 控制面：集中 1 点/宕机影响 %d/%d/冲突 0；非集中 %d 点/影响 1/%d/冲突 3；分片 %d 点/影响 %d/%d/冲突 0\n",
		decisions, decisions, decisions, decisions, shards, decisions/shards, decisions)
}

func max2(a, b int) int {
	if a > b {
		return a
	}
	return b
}
