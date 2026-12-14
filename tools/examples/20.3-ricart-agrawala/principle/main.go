// 20.3 原理版：Ricart-Agrawala 全票互斥的最小账。
// 不依赖任何中间件，时间用整数模拟，输出每次都相同。
package main

import "fmt"

// stamp 是一条 Lamport 时间戳：由逻辑计数 count 和节点编号 id 组成。
// 比较规则：count 小的更早；count 相同则 id 小的更早。这条规则给出全序。
type stamp struct {
	count int
	id    int
}

// earlier 判定 a 是否严格早于 b。全序意味着任意两条不同时间戳都能分出先后，
// 不会出现「互相觉得对方更早」的死循环——这是不死锁的关键。
func earlier(a, b stamp) bool {
	if a.count != b.count {
		return a.count < b.count
	}
	return a.id < b.id
}

// requestVote 模拟节点 r 收到一条请求后的裁决。
// inCS: r 自己是否在临界区；pending: r 已排队、比 in 更早的请求列表。
// 返回 true 表示立即回复（发GREEN票），false 表示排队（暂不回复）。
func requestVote(r int, in stamp, inCS bool, pending []stamp) bool {
	if inCS {
		return false // 自己在临界区，谁都不回
	}
	for _, p := range pending {
		if earlier(p, in) {
			return false // 有更早的未决请求，先服务它，in 排队
		}
	}
	return true
}

// collectAll 模拟一次全票进入：请求者向其余 N-1 个节点各发一条请求，
// 每个节点用 requestVote 裁决。silent 里的节点视为不可达（永远不回）。
// 返回收到的票数；只有拿满 N-1 票才允许进入。
func collectAll(N int, me stamp, silent map[int]bool) (granted int) {
	need := N - 1
	for node := 1; node <= N; node++ {
		if node == me.id {
			continue // 不给自己发
		}
		if silent[node] {
			continue // 不可达：这一票永远等不到
		}
		// 被请求节点空闲、且无更早请求 -> 立即回复
		if requestVote(node, me, false, nil) {
			granted++
		}
	}
	_ = need
	return granted
}

func main() {
	fmt.Println("=== 账1：全序裁决——两条时间戳分得出先后，不会互等 ===")
	pairs := [][2]stamp{
		{{1, 1}, {1, 2}}, // count 相同，比 id
		{{1, 3}, {2, 1}}, // count 不同，比 count
		{{5, 2}, {5, 4}},
	}
	for _, p := range pairs {
		a, b := p[0], p[1]
		var win string
		if earlier(a, b) {
			win = fmt.Sprintf("(%d,%d) 更早", a.count, a.id)
		} else {
			win = fmt.Sprintf("(%d,%d) 更早", b.count, b.id)
		}
		fmt.Printf("  (%d,%d) vs (%d,%d) -> %s\n", a.count, a.id, b.count, b.id, win)
	}
	fmt.Println("  结论：任意两条请求都能排序 -> 冲突有明确胜负 -> 不会互相等 -> 无死锁")
	fmt.Println()

	fmt.Println("=== 账2：同一时间戳下，节点编号小的先进入（公平性来自全序）===")
	me := stamp{10, 1}
	other := stamp{10, 2}
	fmt.Printf("  A=(%d,%d) B=(%d,%d)\n", me.count, me.id, other.count, other.id)
	fmt.Printf("  B 收到 A 后 requestVote -> 立即回复=%t（A 的 id 更小，先服务）\n",
		requestVote(2, me, false, nil))
	fmt.Printf("  A 收到 B 后 requestVote -> 立即回复=%t（B 更晚，A 自己的请求更早，排队）\n",
		requestVote(1, other, false, []stamp{me}))
	fmt.Println()

	fmt.Println("=== 账3：全票进入——拿满 N-1 票才放行 ===")
	for _, N := range []int{3, 5, 10} {
		me := stamp{1, 1}
		got := collectAll(N, me, nil)
		msg := 2 * (N - 1)
		fmt.Printf("  N=%d 需要 %d 票 实收 %d 票 可进入=%t 一次进入消息数=%d\n",
			N, N-1, got, got == N-1, msg)
	}
	fmt.Println()

	fmt.Println("=== 账4：一个节点不可达 -> 全票永远等不齐（零容错）===")
	me = stamp{1, 1}
	got := collectAll(5, me, map[int]bool{3: true})
	fmt.Printf("  N=5 节点3不可达：需要 4 票 实收 %d 票 可进入=%t\n", got, got == 4)
	fmt.Println("  结论：全票的容错是 0，任一节点失联就永久阻塞")
	fmt.Println()

	fmt.Println("=== 账5：多数派——把全票降级为 N/2+1，容忍少数派故障 ===")
	for _, N := range []int{3, 5, 7} {
		quorum := N/2 + 1
		f := N - quorum // 能容忍的故障数
		fmt.Printf("  N=%d 多数派=%d 可容忍 f=%d 个故障（N=2f+1 时取等号）\n", N, quorum, f)
	}
	fmt.Println("  结论：多数派任意两票必相交，牺牲一点票数换来回容忍错")
}
