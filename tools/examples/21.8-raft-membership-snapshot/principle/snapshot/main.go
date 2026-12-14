package main

import "fmt"

// 快照覆盖到 snapIdx/snapTerm；follower 说它的下一条日志在 nextIdx/term。
// 返回 leader 的下一步动作。
func action(snapIdx, snapTerm, nextIdx, term int) string {
	if nextIdx > snapIdx {
		return "补日志：快照还没截断这一段"
	}
	if nextIdx < snapIdx {
		return "发快照：需要的日志已被截断"
	}
	if term == snapTerm {
		return "从快照末尾继续复制"
	}
	return "发快照：同一 index 的历史不同"
}

func main() {
	const idx, term = 100, 2
	cases := [][3]int{{105, 2}, {100, 2}, {100, 1}, {99, 2}}
	for _, c := range cases {
		fmt.Printf("next=%d term=%d → %s\n", c[0], c[1], action(idx, term, c[0], c[1]))
	}
}
