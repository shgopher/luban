package main

import (
	"crypto/sha256"
	"fmt"
)

// 这个文件只做组合数学与状态账，不启动网络、不读取随机源。
// 它回答三件事：quorum 是否必交、三阶段状态何时推进、换主时证据怎么继承。

func subsets(n, q int) [][]int {
	var out [][]int
	cur := make([]int, 0, q)
	var rec func(start int)
	rec = func(start int) {
		if len(cur) == q {
			out = append(out, append([]int(nil), cur...))
			return
		}
		for i := start; i < n; i++ {
			cur = append(cur, i)
			rec(i + 1)
			cur = cur[:len(cur)-1]
		}
	}
	rec(0)
	return out
}

func intersect(a, b []int) []int {
	set := make(map[int]bool, len(a))
	for _, x := range a {
		set[x] = true
	}
	var out []int
	for _, y := range b {
		if set[y] {
			out = append(out, y)
		}
	}
	return out
}

// check 枚举所有大小为 q 的集合对，返回最小交集；若有不相交的一对，给出反例。
func check(n, q int) (int, []int, []int, bool) {
	ss := subsets(n, q)
	minInter := q
	var a, b []int
	disjoint := false
	for i := 0; i < len(ss); i++ {
		for j := i + 1; j < len(ss); j++ {
			it := intersect(ss[i], ss[j])
			if len(it) < minInter {
				minInter = len(it)
			}
			if len(it) == 0 && !disjoint {
				disjoint, a, b = true, ss[i], ss[j]
			}
		}
	}
	return minInter, a, b, disjoint
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h[:4])
}

func main() {
	fmt.Println("=== 任意两个 quorum 的最小交集（穷举所有集合对）===")
	fmt.Printf("%-4s %-4s %-10s %-10s %s\n", "n", "q", "最小交集", "可不相交", "场景")
	for _, c := range []struct {
		n, q int
		name string
	}{
		{4, 3, "PBFT n=4 f=1，q=2f+1（正确）"},
		{7, 5, "PBFT n=7 f=2，q=2f+1（正确）"},
		{4, 2, "n=4 f=1 却用 q=f+1（错误）"},
		{3, 2, "Raft n=3 崩溃模型 q=f+1（不同前提）"},
	} {
		min, a, b, dis := check(c.n, c.q)
		note := "任意两组必相交"
		if dis {
			note = fmt.Sprintf("反例 %v 与 %v 完全不相交", a, b)
		}
		fmt.Printf("%-4d %-4d %-10d %-10v %s\n", c.n, c.q, min, dis, note)
	}

	fmt.Println("\n=== 每请求消息数（n 个副本，含主）===")
	fmt.Printf("%-4s %-12s %-10s %-10s %-8s %-8s\n", "n", "pre-prepare", "prepare", "commit", "reply", "合计")
	for _, n := range []int{4, 7, 10} {
		pre := n - 1
		prep := (n - 1) * (n - 1)
		commit := n * (n - 1)
		reply := n
		fmt.Printf("%-4d %-12d %-10d %-10d %-8d %-8d\n", n, pre, prep, commit, reply, pre+prep+commit+reply)
	}
	fmt.Println("注：不含签名、重传、checkpoint 与 new-view；渐近为 2n²。")

	d := digest("pay-7")
	fmt.Printf("\n=== 三阶段状态账（n=4, f=1, req=pay-7, d=%s）===\n", d)
	fmt.Println("阶段        证据门槛                      推进后的状态")
	fmt.Printf("%-12s %-30s %s\n", "pre-prepare", "主给出 (v=1, seq=7, d)", "assigned：序号 7 临时绑定 d")
	fmt.Printf("%-12s %-30s %s\n", "prepare", "自己 + 2f=2 份同 (v,seq,d)", "prepared：本视图内不再是别的值")
	fmt.Printf("%-12s %-30s %s\n", "commit", "自己 + 2f=2 份同 (v,seq,d)", "committed-local：可以执行并回复")
	fmt.Printf("%-12s %-30s %s\n", "reply", "client 收到 f+1=2 份相同回复", "done：至少一份来自诚实副本")
	fmt.Printf("%-12s %-30s %s\n", "反例", "seq=8 收到 dA 与 dB 两个值", "equivocation 已识别，不提交")

	fmt.Println("\n=== 视图切换：旧 commit 与新 view-change 的交集 ===")
	commitQ := []int{0, 1, 2}
	viewQ := []int{1, 2, 3}
	inter := intersect(commitQ, viewQ)
	fmt.Printf("n=4 f=1：commit quorum=%v，view-change quorum=%v，交集=%v\n", commitQ, viewQ, inter)
	fmt.Printf("(2f+1)+(2f+1)-(3f+1)=%d，其中至多 1 个作恶，至少 %d 个诚实\n", len(inter), len(inter)-1)
	if len(inter) >= 1 {
		fmt.Println("结论：新主必然看到 pay-7 的 commit 证据，new-view 重放它")
	}
}
