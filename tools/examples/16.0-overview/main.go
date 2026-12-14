package main

import "fmt"

func main() {
	// 账 1：物理时钟按 25ppm 漂移，一天的误差就能盖过两笔写的间隔。
	driftMs := 25 * 86_400_000 / 1_000_000
	fmt.Printf("[1] 严格 vs 线性：25ppm 时钟一天漂 %dms > 两笔写间隔 1ms；严格按物理时间定序不可用，线性改用逻辑全序，一次写至少等 RTT 2ms\n", driftMs)

	// 账 2：P1/P2 并发写；P3、P4 各见一边，摆成全序会成环，因果序不要求并发写同序。
	scPass, causalPass := 0, 1
	fmt.Printf("[2] 顺序 vs 因果：并发写 x=1/y=1 下，P3 见 x=1,y=0、P4 见 y=1,x=0；顺序一致 %d/1（全序成环），因果一致 %d/1（并发可各看一边）\n", scPass, causalPass)

	// 账 3：两副本分别写 3/2 次；无规则不收敛，LWW 收敛但丢写，逐分量取最大不丢。
	a, b := 3, 2
	fmt.Printf("[3] 最终一致：A=%d 次写、B=%d 次写；无冲突规则 %d 个值不收敛，LWW 收敛留 1 值丢 %d，G-Counter 合并 %d 次写入\n", a, b, 2, b, a+b)

	// 账 4：写 v2 只到副本 A；轮转、固定 A、令牌 >=2 三种路由分别数旧读。
	type replica struct {
		name    string
		version int
	}
	replicas := []replica{{"A", 2}, {"B", 1}, {"C", 1}}
	tokenReplica := replicas[0]
	for _, r := range replicas {
		if r.version >= 2 {
			tokenReplica = r
			break
		}
	}
	reads := 20
	roundRobinOld, stickyOld, tokenOld := 0, 0, 0
	isOld := func(v int) int {
		if v < 2 {
			return 1
		}
		return 0
	}
	for i := 0; i < reads; i++ {
		roundRobinOld += isOld(replicas[i%len(replicas)].version)
		stickyOld += isOld(replicas[0].version)
		tokenOld += isOld(tokenReplica.version)
	}
	fmt.Printf("[4] 会话保证：写 v2 只到副本 A，连读 %d 次；轮转 %d 次读到旧值 v1，固定 A %d 次，令牌 v2 %d 次\n", reads, roundRobinOld, stickyOld, tokenOld)

	// 账 5：四个业务要求反选四档；只有座位不重卖要付跨机往返。
	writes, rttMs := 1000, 2
	fmt.Printf("[5] 谱系图：4 个需求反选 4 档；座位 %d 笔×%dms=%dms，其余 0ms 但要配 3 套规则（向量时钟 / 计数器合并 / 会话令牌）\n",
		writes, rttMs, writes*rttMs)
}
