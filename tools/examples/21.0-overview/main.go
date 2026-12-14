package main

// 21 章概论的五笔整数账：全部输入固定，不联网、不取系统时间、不用随机数。
// [1] 三性质正交  [2] quorum 相交  [3] 日志匹配  [4] 租约  [5] BFT 门槛。

import "fmt"

// ============================================================================
// [1] 三性质：同意 / 有效 / 终止，三条各量各的
// ============================================================================

type execution struct {
	name              string
	values            []int // 各正常节点决定的值；空切片表示都没决定
	proposed, correct int   // 被提议过的值 / 正常节点总数
}

func checkProperties(e execution) (agreement, validity, termination bool) {
	// 一致性：任意两个正常节点决定的值相同；没人决定时没有「两个不同的决定」，仍成立。
	agreement = true
	for i := 1; i < len(e.values); i++ {
		if e.values[i] != e.values[0] {
			agreement = false
		}
	}
	// 有效性：若有决定，值必须有人提过；没人决定时同样平凡满足。
	validity = len(e.values) == 0 || e.values[0] == e.proposed
	// 终止性：每个正常节点都决定了。
	termination = len(e.values) == e.correct
	return
}

func account1() {
	fmt.Println("=== [1] 三性质正交：四条执行逐项判定 ===")
	for _, e := range []execution{
		{"正常决定", []int{7, 7}, 7, 2},
		{"脑裂双值", []int{7, 8}, 7, 2},
		{"返回默认值", []int{0, 0}, 7, 2},
		{"永远不决定", []int{}, 7, 2},
	} {
		a, v, t := checkProperties(e)
		fmt.Printf("%s：一致性=%v 有效性=%v 终止性=%v\n", e.name, a, v, t)
	}
	fmt.Println()
}

// ============================================================================
// [2] quorum 相交：两个多数派的最小交集 = 2q−N
// ============================================================================

func account2() {
	fmt.Println("=== [2] quorum 相交：2q−N 是最小交集 ===")
	for _, c := range []struct{ n, q int }{
		{3, 2}, {4, 3}, {5, 3}, {7, 4},
	} {
		fmt.Printf("N=%d q=%d 交集=%d\n", c.n, c.q, 2*c.q-c.n)
	}
	fmt.Println("W+R>N 一例：N=5 W=2 R=4 -> 写∩读相交，但 2W=4 <= 5，两次写可不相交")
	fmt.Println("崩溃模型 N=2f+1：f=1 -> N=3 q=2；拜占庭模型 N=3f+1：f=1 -> N=4 q=3")
	fmt.Println()
}

// ============================================================================
// [3] 日志匹配：提交集 ∩ 选举集 != ∅，只投给日志至少一样新的候选人
// ============================================================================

type logTail struct {
	index int
	term  int
}

func atLeastAsUpToDate(candidate, voter logTail) bool {
	if candidate.term != voter.term {
		return candidate.term > voter.term
	}
	return candidate.index >= voter.index
}

func account3() {
	fmt.Println("=== [3] 日志匹配：提交集 {1,2,3} 含 (index=7, term=2, 扣100) ===")
	committed := logTail{index: 7, term: 2}
	for _, c := range []struct {
		name string
		tail logTail
	}{
		{"候选人 D", logTail{index: 6, term: 2}},
		{"候选人 E", logTail{index: 7, term: 1}},
		{"候选人 F", logTail{index: 8, term: 2}},
	} {
		verdict := "交集节点可投"
		if !atLeastAsUpToDate(c.tail, committed) {
			verdict = "交集节点拒投"
		}
		fmt.Printf("%s 最后 (%d,%d)：%s\n", c.name, c.tail.index, c.tail.term, verdict)
	}
	fmt.Println("结论：缺条目或任期更旧都凑不齐票，新主必含全部已提交条目")
	fmt.Println()
}

// ============================================================================
// [4] 租约：确认次数、漂移余量、双端空档、fencing 令牌
// ============================================================================

func account4() {
	fmt.Println("=== [4] 租约：用时间换一次往返 ===")
	qps, ttlMs := 10000.0, 10000.0
	perRead := qps
	perLease := 1000.0 / ttlMs
	fmt.Printf("QPS=%.0f T=10s：每次确认 %.2f 往返/秒，租约 %.2f 往返/秒，省 %.0f×\n",
		qps, perRead, perLease, perRead/perLease)
	ppm := 100.0 // 百万分之一：100ppm 每秒最多差 0.1ms
	driftMs := ttlMs * ppm / 1e6
	fixedMs := 50.0
	epsMs := driftMs + fixedMs
	stopMs := ttlMs - epsMs
	fmt.Printf("漂移：T=10s rho=100ppm -> %.1fms；固定开销 %.0fms -> ε=%.1fms\n", driftMs, fixedMs, epsMs)
	fmt.Printf("持租方最晚停手 %.3fs，授租方最早授新 %.3fs，空档 %.1fms\n",
		stopMs/1000, ttlMs/1000, epsMs)
	oldRev, curRev := int64(7), int64(9)
	fmt.Printf("fencing：旧 rev=%d != 当前 rev=%d -> 拒写；新 rev=%d -> 放行\n", oldRev, curRev, curRev)
	fmt.Println()
}

// ============================================================================
// [5] BFT：3f+1 副本、2f+1 quorum，交集留 f+1 台诚实节点
// ============================================================================

func account5() {
	fmt.Println("=== [5] BFT 门槛：交集里必须留诚实节点 ===")
	for _, f := range []int{1, 2} {
		n, q := 3*f+1, 2*f+1
		overlap := 2*q - n
		fmt.Printf("f=%d: N=%d q=%d 交集=%d=f+1，诚实至少 1 台；提交需 %d 个 commit\n",
			f, n, q, overlap, q)
	}
	fmt.Println("反例 N=3 q=2：交集=1=f，可能是说谎者本人")
}

func main() {
	account1()
	account2()
	account3()
	account4()
	account5()
}
