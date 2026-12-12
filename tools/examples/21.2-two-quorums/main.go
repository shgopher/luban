package main

// 21.2 两种 quorum 的对照实验：多数派 quorum（majority quorum）与读写 quorum（read/write quorum）。
//
// 这个程序不依赖任何外部组件，`go run .` 就能跑；所有结论都由穷举或确定性模拟得出，
// 不含随机数，所以每次输出完全一致。

import (
	"fmt"
	"strings"
)

// ============================================================================
// 基础集合工具：用一个 uint 位图表示「N 个节点里的一个子集」
// ============================================================================

// popcount 统计位图里 1 的个数，也就是这个子集的大小。
func popcount(x uint) int {
	c := 0
	for ; x > 0; x &= x - 1 {
		c++
	}
	return c
}

// subsets 返回 {0..n-1} 的全部 k 元子集。
func subsets(n, k int) []uint {
	var out []uint
	for m := uint(0); m < 1<<uint(n); m++ {
		if popcount(m) == k {
			out = append(out, m)
		}
	}
	return out
}

// setName 把位图写成 {A,B,C} 这种可读形式。
func setName(m uint, n int) string {
	var sb strings.Builder
	sb.WriteString("{")
	first := true
	for i := 0; i < n; i++ {
		if m&(1<<uint(i)) != 0 {
			if !first {
				sb.WriteString(",")
			}
			sb.WriteString(string(rune('A' + i)))
			first = false
		}
	}
	sb.WriteString("}")
	return sb.String()
}

// minIntersection 在所有 |A|=a、|B|=b 的集合对里找出最小的交集大小，并返回达成它的那一对。
func minIntersection(n, a, b int) (int, uint, uint) {
	best := n + 1
	var ba, bb uint
	for _, x := range subsets(n, a) {
		for _, y := range subsets(n, b) {
			if c := popcount(x & y); c < best {
				best, ba, bb = c, x, y
			}
		}
	}
	return best, ba, bb
}

// disjointPair 找一对完全不相交的 a 元集合与 b 元集合；找不到返回 ok=false。
func disjointPair(n, a, b int) (uint, uint, bool) {
	for _, x := range subsets(n, a) {
		for _, y := range subsets(n, b) {
			if x&y == 0 {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

func header(title string) {
	fmt.Printf("\n=== %s ===\n", title)
}

// ============================================================================
// 实验 1：多数派 quorum 的交集
// ============================================================================

func exp1() {
	header("实验 1：多数派 quorum（q = N/2+1）——任意两个多数派的最小交集")
	fmt.Println("N  q  最小交集  存在不相交对  容错 f=N-q  quorum 个数 C(N,q)")
	for n := 3; n <= 7; n++ {
		q := n/2 + 1
		min, _, _ := minIntersection(n, q, q)
		_, _, dis := disjointPair(n, q, q)
		fmt.Printf("%d  %d  %-8d  %-12v  %-10d  %d\n", n, q, min, dis, n-q, len(subsets(n, q)))
	}
	fmt.Println("读法：最小交集恒 ≥ 1 —— 两个多数派必然碰头。这就是共识算法全部安全性的地基。")
}

// ============================================================================
// 实验 2：读写 quorum 的交集（N=5 的 W×R 矩阵）
// ============================================================================

func exp2() {
	header("实验 2：读写 quorum（W 个写确认 + R 个读响应）——N=5 的 W×R 矩阵")
	n := 5
	fmt.Println("行 = W（写要几个副本确认），列 = R（读要问几个副本）")
	fmt.Print("W\\R ")
	for r := 1; r <= n; r++ {
		fmt.Printf("%6d", r)
	}
	fmt.Println("\n     " + strings.Repeat("------", n))
	for w := 1; w <= n; w++ {
		fmt.Printf("%-5d", w)
		for r := 1; r <= n; r++ {
			min, _, _ := minIntersection(n, w, r)
			fmt.Printf("%6d", min)
		}
		fmt.Println()
	}
	fmt.Println("读法：格子里是「写集合与读集合的最小交集」。")
	fmt.Println("      最小交集 ≥ 1 ⇔ W+R>N（这条等价性在实验 3 里穷举验证）。")
	fmt.Println("      注意 W 与 R 是两个独立参数，可以不相等；多数派 quorum 只有一个 q。")
}

// ============================================================================
// 实验 3：W+R>N 只保证「写∩读」，不保证「写∩写」
// ============================================================================

func exp3() {
	header("实验 3：W+R>N 只保证「写∩读 ≠ ∅」，不保证「写∩写 ≠ ∅」")
	fmt.Println("穷举 N=3..7 的全部 (W,R)，筛出「W+R>N 成立、但存在两个不相交的写集合」的组合：")
	fmt.Println("N  W  R  W+R  2W   不相交的两次写")
	total, bad := 0, 0
	for n := 3; n <= 7; n++ {
		for w := 1; w <= n; w++ {
			for r := 1; r <= n; r++ {
				if w+r <= n {
					continue // 这一格连「读能看到写」都不保证，先不管
				}
				total++
				x, y, dis := disjointPair(n, w, w)
				if dis {
					bad++
					fmt.Printf("%d  %d  %d  %-4d %-4d %s 与 %s\n", n, w, r, w+r, 2*w, setName(x, n), setName(y, n))
				}
			}
		}
	}
	fmt.Printf("\n满足 W+R>N 的组合共 %d 组，其中 %d 组（%.0f%%）允许两次写完全不相交。\n",
		total, bad, float64(bad)/float64(total)*100)
	fmt.Println("读法：多数派 quorum 用同一个 q 覆盖「选举」和「提交」两件事，所以有两次交集——")
	fmt.Println("      提交集 ∩ 选举集 ≠ ∅（实验 6）。读写 quorum 只有一次交集（写 ∩ 读），")
	fmt.Println("      写与写之间没有任何保证：两次写可以落在完全不相交的副本上，各自都返回成功。")
}

// ============================================================================
// 实验 4：并发写 + LWW —— 读对了，写丢了
// ============================================================================

// replica 是无主复制里的一个副本：存一个 (版本号, 值)。
type replica struct {
	name string
	ver  int
	val  string
}

func (r *replica) show() string { return fmt.Sprintf("%s=(v%d,%q)", r.name, r.ver, r.val) }

// write 把 (ver,val) 写到 targets 这些副本上；写用 LWW（版本高的赢）。
// 返回确认数，调用方判断是否 ≥ W。
func write(rs []*replica, targets []int, ver int, val string) int {
	acked := 0
	for _, i := range targets {
		if ver > rs[i].ver { // LWW：只有版本更高才覆盖
			rs[i].ver, rs[i].val = ver, val
		}
		acked++ // 副本收到了这次写（哪怕 LWW 判它输掉）
	}
	return acked
}

// read 从 targets 这些副本里取版本最高的值；返回 (值, 实际问到的副本数)。
func read(rs []*replica, targets []int) (string, int) {
	best := -1
	val := ""
	for _, i := range targets {
		if rs[i].ver > best {
			best, val = rs[i].ver, rs[i].val
		}
	}
	return val, len(targets)
}

func exp4() {
	header("实验 4：W+R>N 成立时，并发写会静默丢掉一个（两个客户端都收到「成功」）")
	const N, W, R = 3, 2, 2
	fmt.Printf("配置：N=%d, W=%d, R=%d，W+R=%d > N=%d ✅\n", N, W, R, W+R, N)
	rs := []*replica{{"A", 0, "init"}, {"B", 0, "init"}, {"C", 0, "init"}}
	fmt.Printf("初始：%s  %s  %s\n", rs[0].show(), rs[1].show(), rs[2].show())

	fmt.Println("\n客户端 X 写 (v1,\"X的值\")，目标 {A,B}：")
	n := write(rs, []int{0, 1}, 1, "X的值")
	fmt.Printf("  确认 %d 个 ≥ W=%d → 返回客户端「成功」\n", n, W)

	fmt.Println("客户端 Y 并发写 (v2,\"Y的值\")，目标 {B,C}：")
	n = write(rs, []int{1, 2}, 2, "Y的值")
	fmt.Printf("  确认 %d 个 ≥ W=%d → 返回客户端「成功」\n", n, W)

	fmt.Printf("\n写入后：%s  %s  %s\n", rs[0].show(), rs[1].show(), rs[2].show())

	fmt.Println("\n现在所有可能的读（R=2 个副本）：")
	for _, t := range [][]int{{0, 1}, {0, 2}, {1, 2}} {
		v, cnt := read(rs, t)
		names := make([]string, len(t))
		for i, idx := range t {
			names[i] = rs[idx].name
		}
		fmt.Printf("  读 {%s}（问了 %d 个）→ %q\n", strings.Join(names, ","), cnt, v)
	}

	fmt.Println("\n读法：每一次读都满足 W+R>N，都取最高版本，结果一致 —— 读这一侧完全正确。")
	fmt.Println("      但 X 的写被 LWW 判为输家：A 上还留着 (v1,\"X的值\")，可它的版本号低于 v2，")
	fmt.Println("      任何一次读取最高版本都只会返回 \"Y的值\"。X 收到的是「成功」，它的写却再也读不出来。")
	fmt.Println("      W+R>N 保证的是「读看得到最近一次成功的写」，")
	fmt.Println("      完全没有保证「已确认的写不丢」——那是共识算法的提交协议负责的事。")
}

// ============================================================================
// 实验 5：sloppy quorum（hinted handoff）——写成功、读不到
// ============================================================================

func exp5() {
	header("实验 5：sloppy quorum（临时副本）——W+R>N 的前提被打破，写成功但读不到")
	const N, W, R = 3, 2, 2
	fmt.Printf("配置：N=%d, W=%d, R=%d，W+R=%d > N=%d ✅\n", N, W, R, W+R, N)
	rs := []*replica{{"A", 0, "init"}, {"B", 0, "init"}, {"C", 0, "init"}}
	hint := &replica{"T(临时)", 0, "init"} // 代替 B 接收写的临时节点

	fmt.Println("B、C 暂时不可达。客户端写 (v1,\"新值\")：")
	fmt.Println("  A 确认成功；B 不可达 → 交给临时副本 T（hinted handoff）")
	write(rs, []int{0}, 1, "新值")
	write([]*replica{hint}, []int{0}, 1, "新值")
	fmt.Printf("  确认 2 个 ≥ W=%d → 返回客户端「成功」\n", W)
	fmt.Printf("  写集合 = {A, T}，其中 T 不在 N=%d 个正式副本里\n", N)

	fmt.Println("\nB、C 恢复（数据仍是旧值）。客户端读 {B,C}：")
	v, cnt := read(rs, []int{1, 2})
	fmt.Printf("  问了 %d 个 ≥ R=%d → 返回 %q\n", cnt, R, v)
	fmt.Println("  写集合 {A,T} ∩ 读集合 {B,C} = ∅")

	fmt.Println("\n读法：W+R>N 这条不等式有一个隐含前提——写集合与读集合都取自同一组 N 个副本。")
	fmt.Println("      一旦允许「临时副本」顶替，写集合就跑出了 N 的范围，交集保证直接失效。")
	fmt.Println("      严格 quorum 的做法是：凑不够 W 就拒绝写（用可用性换正确性）。")
}

// ============================================================================
// 实验 6：对照 —— 多数派 quorum 在 Raft 里被用了两次
// ============================================================================

// committed 表示「已提交条目 e 落在哪些节点上」（一个多数派）。
func exp6() {
	header("实验 6：对照 —— 多数派 quorum 被用了两次（提交一次、选举一次）")
	for _, n := range []int{3, 5, 7} {
		q := n/2 + 1
		min, qc, _ := minIntersection(n, q, q)
		fmt.Printf("\nN=%d，q=%d，提交集 Qc=%s\n", n, q, setName(qc, n))
		fmt.Println("  枚举所有可能的选举集 Qv，看「日志里没有该条目的候选人」最多能拿几票：")
		worst := 0
		worstQv := uint(0)
		for _, qv := range subsets(n, q) {
			// 交集中的节点有该条目，按「日志至少一样新」规则会拒绝投给缺条目的候选人。
			// 所以候选人只能拿到 Qv \ Qc 里的票（他自己也在 Qv 里，同样受这条规则约束）。
			votes := popcount(qv &^ qc)
			if votes > worst {
				worst, worstQv = votes, qv
			}
		}
		fmt.Printf("  Qc∩Qv 最小 %d 个节点；缺条目的候选人最多得 %d 票（Qv=%s），需要 %d 票 → %s\n",
			min, worst, setName(worstQv, n), q, map[bool]string{true: "选不上", false: "可能当选"}[worst < q])
	}
	fmt.Println("\n读法：多数派 quorum 在 Raft 里出现在两个地方——提交（AppendEntries 收到多数派 ACK）")
	fmt.Println("      与选举（RequestVote 收到多数派赞成）。两个多数派必相交，交集里的节点")
	fmt.Println("      带着已提交条目，按「日志至少一样新」拒绝缺条目的候选人，于是新 leader")
	fmt.Println("      必然包含所有已提交条目。这是「已确认的写不丢」的来源，")
	fmt.Println("      读写 quorum 没有对应机制（实验 4）。")
}

// ============================================================================
// 实验 7：两种 quorum 的对照表
// ============================================================================

func exp7() {
	header("实验 7：两种 quorum 的对照")
	rows := [][]string{
		{"对比项", "多数派 quorum（majority quorum）", "读写 quorum（read/write quorum）"},
		{"谁在用", "Raft / Paxos / ZAB / PBFT 等共识算法内部", "Dynamo / Cassandra / Riak 等无主复制系统"},
		{"参数", "一个 q = ⌊N/2⌋+1", "两个独立参数 W 与 R"},
		{"约束条件", "2q > N", "W + R > N"},
		{"保证的交集", "提交集 ∩ 选举集 ≠ ∅（两次）", "写集合 ∩ 读集合 ≠ ∅（一次）"},
		{"回答的问题", "哪个决定算数？已提交的不丢", "读能不能看到最近一次成功的写"},
		{"是不是算法", "是完整共识算法的一部分（还有任期/编号/日志/选举限制）", "不是算法，只是一个配置条件"},
		{"并发写", "leader 定序，只有一个赢", "都返回成功，靠 LWW/版本向量事后合并"},
		{"写会不会丢", "已提交的不丢（有提交协议）", "可能丢（实验 4）"},
		{"写成功读不到", "不会（ReadIndex/租约/走日志）", "会（sloppy quorum，实验 5）"},
		{"少数派分区", "不可写、不可选主", "仍可写（只要凑够 W）"},
		{"典型一致性", "线性一致", "最终一致 / 读己之写"},
	}
	widths := make([]int, len(rows[0]))
	for _, r := range rows {
		for i, c := range r {
			if w := len([]rune(c)); w > widths[i] {
				widths[i] = w
			}
		}
	}
	for _, r := range rows {
		parts := make([]string, len(r))
		for i, c := range r {
			pad := widths[i] - len([]rune(c))
			parts[i] = c + strings.Repeat(" ", pad)
		}
		fmt.Println(strings.Join(parts, " | "))
	}
	fmt.Println("\n读法：两行都叫 quorum，但它们回答的是两个不同的问题，")
	fmt.Println("      一个是共识算法的零件，一个是副本读写的配置条件。")
}

func main() {
	exp1()
	exp2()
	exp3()
	exp4()
	exp5()
	exp6()
	exp7()

	// 收尾：把关键结论按一行一条打出来，方便和正文逐条对照。
	header("结论速查")
	lines := []string{
		"1. 多数派 quorum 的 q 只有一个，且同时用于提交与选举 → 两次交集 → 已提交的不丢。",
		"2. 读写 quorum 的 W、R 互相独立，只保证写∩读 ≠ ∅ → 读得对，但写可能丢。",
		"3. W+R>N 成立时仍有相当比例的 (W,R) 允许两次写完全不相交（实验 3 的百分比）。",
		"4. W+R>N 是配置条件，不是算法：它不规定谁定序、不规定冲突怎么合、不规定故障怎么恢复。",
		"5. Raft/Paxos 是完整共识算法：多数派 + 任期/编号 + 日志匹配 + 选举限制，缺一不可。",
	}
	for _, l := range lines {
		fmt.Println(l)
	}
}
