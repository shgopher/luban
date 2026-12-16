package main

import "fmt"

// 第 7 章概论的五笔整数账：只依赖 Go 标准库，不联网、不取系统时间、不用随机数。
// 输入全部写死在代码里，改一个常量就能看结论怎么变。
func main() {
	// 账 1：声明式 vs 命令式。1000 个容器，一天里每个挂一次。
	containers, crashesPerDay := 1000, 1
	manualRestarts := containers * crashesPerDay          // 命令式：每次挂都要人补一次
	declarations := 1                                     // 声明式：只写一次「我要 1000 个」
	fmt.Printf("[1] 声明式：%d 容器、每个每天挂 %d 次；命令式要人补 %d 次，声明式只写 %d 行期望、控制器自己补满\n",
		containers, crashesPerDay, manualRestarts, declarations)

	// 账 2：Pod 是调度单位。3 个容器进同一个 Pod 共享一个网络命名空间 → 1 个 IP；
	// 拆成 3 个独立 Pod → 3 个 IP。Service 用一个固定 VIP 盖住后面这些会变的 Pod IP。
	containersInPod, standalonePods := 3, 3
	ipInOnePod, ipIfSplit := 1, standalonePods
	fmt.Printf("[2] Pod：%d 个容器放一个 Pod 占 %d 个 IP；拆成 %d 个 Pod 占 %d 个 IP；Service 用 1 个 VIP 盖住它们\n",
		containersInPod, ipInOnePod, standalonePods, ipIfSplit)

	// 账 3：调谐循环。期望 3 副本，被人误删到 2，控制器每次循环把差额补回。
	desired, observed := 3, 2
	drift := desired - observed
	afterReconcile := observed + drift
	fmt.Printf("[3] 调谐：期望 %d、现状 %d，差额 %d；一次循环建 %d 个 → 现状 %d，与期望一致（收敛）\n",
		desired, observed, drift, drift, afterReconcile)

	// 账 4：滚动更新。10 副本，maxSurge=25% 向上取整，maxUnavailable=25% 向下取整。
	replicas := 10
	surge := (replicas*25 + 99) / 100   // ceil(2.5)=3
	unavailable := replicas * 25 / 100  // floor(2.5)=2
	totalCap := replicas + surge
	minAvailable := replicas - unavailable
	fmt.Printf("[4] 滚动更新：%d 副本，maxSurge 25%%→向上取整 %d，maxUnavailable 25%%→向下取整 %d；总量上限 %d、可用下限 %d\n",
		replicas, surge, unavailable, totalCap, minAvailable)

	// 账 5：调度 filter → score → bind。3 个节点空余 CPU 分别 2/8/4，Pod 要 2。
	// filter：留下空余 >= 请求的；score：选空余最多的（打散）；bind：绑定到它。
	freeCPU := []int{2, 8, 4}
	requestCPU := 2
	passed := 0
	bestIdx := -1
	bestFree := -1
	for i, free := range freeCPU {
		if free >= requestCPU {
			passed++
			if free > bestFree {
				bestFree = free
				bestIdx = i
			}
		}
	}
	fmt.Printf("[5] 调度：节点空余 CPU %v、Pod 要 %d；filter 留下 %d 个，score 选节点 %d（空余 %d）→ bind\n",
		freeCPU, requestCPU, passed, bestIdx, bestFree)
}
