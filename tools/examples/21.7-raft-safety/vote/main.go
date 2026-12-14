// 21.7 原理版之一：选举限制「日志至少一样新」逐票判定。
// 读法：logs 只记每个位置的 term；lastTerm 是末条 term，lastIndex 是日志条数。
// 规则：先比 lastTerm，大者更新；相等再比 lastIndex，长（≥）者更新。
package main

import "fmt"

type log []int

func last(l log) (term, index int) {
	if len(l) == 0 {
		return 0, 0
	}
	return l[len(l)-1], len(l)
}

// upToDate：候选人 cand 是否至少和投票人 voter 一样新
func upToDate(voter, cand log) bool {
	vt, vi := last(voter)
	ct, ci := last(cand)
	if ct != vt {
		return ct > vt // 先比末条任期
	}
	return ci >= vi // 任期相同才比长度
}

type pair struct {
	name string
	voter log
	cand  log
}

func main() {
	cases := []pair{
		// 原稿错误版：S4 在 (b) 被写成 [1,3,3]，(c) 里它应拒绝 term=2 的 S1。
		{"原稿错误(c)：S4 [1,3,3] 投 S1 [1,2]", log{1, 3, 3}, log{1, 2}},
		// 论文正确版：S4 在 (b) 仍是 [1]，(c) 里它投赞成，S1 才能当选 term 4。
		{"论文正确(c)：S4 [1] 投 S1 [1,2]", log{1}, log{1, 2}},
		// (d) 里 S5 [1,3] 回来竞选 term 5，逐票判定。
		{"(d) S2 [1,2] 投 S5 [1,3]", log{1, 2}, log{1, 3}},
		{"(d) S3 [1,2] 投 S5 [1,3]", log{1, 2}, log{1, 3}},
		{"(d) S4 [1] 投 S5 [1,3]", log{1}, log{1, 3}},
		// 长度陷阱：更长但末条任期更旧，仍要拒绝。
		{"长度陷阱 [1,2,2] 投 [1,3]", log{1, 2, 2}, log{1, 3}},
		// 完全相同：赞成。
		{"相同 [1,3] 投 [1,3]", log{1, 3}, log{1, 3}},
	}
	fmt.Println("| 场景 | 投票人末条(term,idx) | 候选人末条(term,idx) | 投赞成 |")
	fmt.Println("|---|---|---|---|")
	for _, c := range cases {
		vt, vi := last(c.voter)
		ct, ci := last(c.cand)
		fmt.Printf("| %s | (%d,%d) | (%d,%d) | %v |\n", c.name, vt, vi, ct, ci, upToDate(c.voter, c.cand))
	}
}
