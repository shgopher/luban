package main

import "fmt"

// 第 20 章概论的五笔整数账。只用标准库，不取系统时间、不联网、不用随机数，
// 因此本机与远程输出逐字一致。数字是算例，不是生产阈值。
func main() {
	// [1] 三条要求正交：把「算不算互斥」拆成三条各自独立成立的判定
	type exec struct {
		name                       string
		safety, liveness, faulttol bool
	}
	for _, e := range []exec{
		{"正常运行", true, true, true},
		{"脑裂双持有者", false, true, true},
		{"永久阻塞", true, false, true},
		{"协调者宕机后全员停摆", true, true, false},
	} {
		fmt.Printf("[1] %s：安全性=%v 活性=%v 容错=%v\n", e.name, e.safety, e.liveness, e.faulttol)
	}

	// [2] 一次加锁的请求 + 回复消息数：集中式固定 2 条，全票 2(N-1)，令牌环稳态 1 条
	for _, n := range []int{3, 5, 10} {
		fmt.Printf("[2] N=%d：集中式 %d 条，全票通过 %d 条，令牌环 %d 条\n",
			n, 2, 2*(n-1), 1)
	}

	// [3] 令牌环：平均等待跳数 (N-1)/2，最坏 N-1 跳
	for _, n := range []int{3, 5, 10, 50} {
		fmt.Printf("[3] N=%d：平均等待 %.1f 跳，最坏 %d 跳\n", n, float64(n-1)/2.0, n-1)
	}

	// [4] 租约与 fencing：T=10s、ρ=100ppm -> 漂移余量 1ms，加 50ms 固定开销 -> ε=51ms
	const Tms = 10000
	const driftms = 1 // T×ρ = 10000ms × 100ppm = 1ms
	const fixedms = 50 // NTP 跳变 / 调度延迟 / GC 停顿的保守兜底
	eps := driftms + fixedms
	fmt.Printf("[4] 租约：T=%dms 漂移=%dms 固定开销=%dms ε=%dms 空档=%dms\n",
		Tms, driftms, fixedms, eps, eps)
	const cur = 9
	for _, rev := range []int{7, 9, 10} {
		verdict := "拒写"
		if rev >= cur { // 小于当前值拒绝，相等或更大放行（当前持有者要能连续写）
			verdict = "放行"
		}
		fmt.Printf("[4] fencing：rev=%d cur=%d -> %s\n", rev, cur, verdict)
	}

	// [5] 全票通过靠 Lamport 时间戳比先后：先比计数器，平局用节点号打破
	type req struct{ ts, node int }
	cases := []struct{ a, b req }{
		{req{5, 1}, req{6, 2}}, // 计数器小的先
		{req{5, 1}, req{5, 2}}, // 平局：节点号小的先
		{req{4, 3}, req{5, 1}}, // a 计数器更小，虽节点号大仍先
	}
	for _, c := range cases {
		winner := "A"
		if c.b.ts < c.a.ts || (c.b.ts == c.a.ts && c.b.node < c.a.node) {
			winner = "B"
		}
		fmt.Printf("[5] (ts=%d,node=%d) vs (ts=%d,node=%d)：先进入 %s\n",
			c.a.ts, c.a.node, c.b.ts, c.b.node, winner)
	}
}
