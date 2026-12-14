// 21.7 原理版之二：论文 Figure 8 的完整时序（纠正原稿在 (b) 的错误）。
// 关键点：(b) 里 S5 用 S3/S4/自己当选后，只在自己 index 2 追加一条 term 3；
// S3/S4 此刻仍是 [1]，所以 (c) 里末条 term=2 的 S1 才能拿到它们的票当选 term 4。
// 所有选举都用同一个 upToDate 规则逐票判定，杜绝「文字说当选、代码却矛盾」。
package main

import "fmt"

type srv struct {
	name string
	log  []int // 只记每个位置的 term
}

func last(l []int) (term, index int) {
	if len(l) == 0 {
		return 0, 0
	}
	return l[len(l)-1], len(l)
}

func upToDate(voter, cand []int) bool {
	vt, vi := last(voter)
	ct, ci := last(cand)
	if ct != vt {
		return ct > vt
	}
	return ci >= vi
}

func show(step string, ss []srv) {
	fmt.Printf("\n%s\n", step)
	for _, s := range ss {
		fmt.Printf("  %s: %v\n", s.name, s.log)
	}
}

// 逐个投票人判定，返回赞成票数（含候选人自己那一票由调用方传入）
func campaign(label string, cand []int, ss []srv, voterIdx []int, selfVotes int) int {
	fmt.Printf("\n%s\n", label)
	yes := selfVotes
	for _, i := range voterIdx {
		ok := upToDate(ss[i].log, cand)
		vt, vi := last(ss[i].log)
		ct, ci := last(cand)
		fmt.Printf("  %s 末条(%d,%d) vs 候选末条(%d,%d) → %v\n", ss[i].name, vt, vi, ct, ci, ok)
		if ok {
			yes++
		}
	}
	win := yes >= 3
	fmt.Printf("  得票 %d/5 → %v\n", yes, map[bool]string{true: "当选", false: "选不上"}[win])
	return yes
}

func main() {
	ss := []srv{
		{"S1", []int{1, 2}},
		{"S2", []int{1, 2}},
		{"S3", []int{1}},
		{"S4", []int{1}},
		{"S5", []int{1}},
	}
	show("(a) S1（term 2）把 index 2 的条目复制给 S2：", ss)

	// (b) S5 竞选 term 3：此时 S5 日志是 [1]，与 S3/S4 一样新，拿到 S3、S4 + 自己 = 3 票。
	campaign("(b) S5 竞选 term 3（投票时 S5 日志=[1]）：", []int{1}, ss, []int{2, 3}, 1)
	// 当选后 S5 在 index 2 追加一条 term 3 的不同条目；S3/S4 仍是 [1]。
	ss[4].log = []int{1, 3}
	show("(b) S5 当选后在 index 2 写入 term 3 条目（S3/S4 未收到复制）：", ss)

	// (c) S1 重启，竞选 term 4：S1 日志=[1,2]，S2=[1,2]、S3=[1]、S4=[1] 都投赞成。
	campaign("(c) S1 重启竞选 term 4（S1 日志=[1,2]）：", []int{1, 2}, ss, []int{1, 2, 3}, 1)
	// S1 当选后把 index 2（term 2）复制给 S3 → {S1,S2,S3} 多数派持有它。
	ss[2].log = []int{1, 2}
	show("(c) S1 把 index 2（term 2）复制给 S3 → {S1,S2,S3} 持有它：", ss)

	fmt.Println("\n规则 A（错）：「多数派已复制」就提交 → index 2（term 2）被判已提交")

	// (d) S1 再次崩溃，S5 带 [1,3] 回来竞选 term 5。
	// 逐票判定：S2/S3 末条 term 2 < 3、S4 末条 term 1 < 3，全部赞成。
	yes := campaign("(d) S5 竞选 term 5（S1 已崩溃，不参与投票）：", []int{1, 3}, ss, []int{1, 2, 3}, 1)
	if yes >= 3 {
		// S5 当选后用自己的 term 3 条目覆盖 index 2。
		for _, i := range []int{1, 2, 3} {
			if len(ss[i].log) >= 2 {
				fmt.Printf("  覆盖 %s 的 index 2：term %d → term 3\n", ss[i].name, ss[i].log[1])
				ss[i].log[1] = 3
			} else {
				fmt.Printf("  给 %s 追加 index 2：term 3\n", ss[i].name)
				ss[i].log = append(ss[i].log, 3)
			}
		}
	}
	show("(d) 覆盖后：规则 A 判为「已提交」的 index 2 term 2 已被覆盖：", ss)

	fmt.Println("\n规则 B（对）：只有当前任期的条目才能按多数派直接提交。")
	fmt.Println("  (c) 时 leader 的 term 是 4，index 2 的 term 是 2 → 不算提交；")
	fmt.Println("  S1 必须先在 term 4 提交一条新条目，index 2 才被间接提交。")
	fmt.Println("  图里 S1 还没做到就崩了 → index 2 从未提交 → (d) 覆盖合法，不变式成立。")
}
