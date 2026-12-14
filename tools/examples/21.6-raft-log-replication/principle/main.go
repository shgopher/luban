// 21.6 原理版：日志匹配、nextIndex 逐条回退、多数派提交、提交与应用分层、批大小换算。
// 全部是内存中的确定性计算，不依赖 etcd / 网络；输入与正文手算逐项对应。
package main

import (
	"fmt"
	"sort"
)

type entry struct {
	term int
	cmd  string
}

type raftLog []entry // raftLog[0] 是 index 1

func show(name string, l raftLog) {
	s := ""
	for i, e := range l {
		s += fmt.Sprintf(" %d(t%d:%s)", i+1, e.term, e.cmd)
	}
	fmt.Printf("  %-9s%s\n", name, s)
}

// leader 为 follower 维护 nextIndex（下一条要发的 index）；对不上就退一格。
func backtrack(leader, follower raftLog, next int) int {
	for next > 1 {
		prev := next - 1 // prevLogIndex 从 1 开始
		if prev <= len(leader) && prev <= len(follower) && leader[prev-1].term == follower[prev-1].term {
			break
		}
		fmt.Printf("  nextIndex=%d → prevLogIndex=%d 不一致，退到 %d\n", next, prev, next-1)
		next--
	}
	return next
}

// 五个节点取排序后的第 3 个，即多数派已确认的最高 index。
func commitIndex(match []int) int {
	s := append([]int(nil), match...)
	sort.Ints(s)
	return s[len(s)/2]
}

func scenarioBacktrack() {
	fmt.Println("=== 场景A：follower 在 index 3 分叉，逐条回退 ===")
	leader := raftLog{{1, "a=1"}, {1, "b=2"}, {2, "c=3"}, {2, "d=4"}, {4, "e=5"}, {4, "f=6"}}
	follower := raftLog{{1, "a=1"}, {1, "b=2"}, {3, "x=9"}, {3, "y=9"}}
	show("leader:", leader)
	show("follower:", follower)
	next := backtrack(leader, follower, len(leader)+1)
	fmt.Printf("  停在 nextIndex=%d：prevLogIndex=%d 的 term 相同，从此处覆盖\n", next, next-1)
	follower = append(follower[:next-1:next-1], leader[next-1:]...) // 三下标切断旧底层数组
	show("修复后:", follower)
}

func scenarioCommit() {
	fmt.Println("\n=== 场景B：commitIndex=多数派 matchIndex 的中位数，再查当前任期 ===")
	leader := raftLog{{1, "a=1"}, {1, "b=2"}, {2, "c=3"}, {2, "d=4"}, {4, "e=5"}, {4, "f=6"}}
	for _, match := range [][]int{{6, 6, 6, 4, 3}, {6, 5, 4, 3, 2}, {6, 6, 5, 5, 4}} {
		ci := commitIndex(match)
		t := leader[ci-1].term
		verdict := "不能直接提交：旧任期条目，须等当前任期条目先提交"
		if t == 4 {
			verdict = "可提交（多数派 + 当前任期）"
		}
		fmt.Printf("  match=%v → commitIndex=%d（该条目 term=%d，当前 term=4）→ %s\n", match, ci, t, verdict)
	}
}

func scenarioMatching() {
	fmt.Println("\n=== 场景C：日志匹配不变量 ===")
	a := raftLog{{1, "a=1"}, {1, "b=2"}, {2, "c=3"}}
	b := raftLog{{1, "a=1"}, {1, "b=2"}, {2, "c=3"}, {2, "d=4"}}
	fmt.Printf("  index 1..3 的 (term,cmd) 逐项相同 → 短日志是长日志的前缀：%v\n", equalPrefix(a, b))
	bad := raftLog{{1, "a=1"}, {1, "b=2"}, {2, "x=9"}}
	fmt.Printf("  index 3 同为 term=2 却 cmd 不同（%s vs %s）→ 同 index 同 term 必同命令，%s\n",
		a[2].cmd, bad[2].cmd, "正确实现不可达")
}

func equalPrefix(a, b raftLog) bool {
	if len(a) > len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func scenarioThroughput() {
	fmt.Println("\n=== 场景D：批大小 / RTT 换算（批 100 条 × 200B）===")
	for _, rtt := range []float64{0.001, 0.03} {
		for _, batch := range []int{1, 100} {
			mbps := float64(batch*200) / rtt / 1e6
			fmt.Printf("  RTT=%5.0fms 批=%3d 条 → %.4f MB/s\n", rtt*1000, batch, mbps)
		}
	}
}

func scenarioApply() {
	fmt.Println("\n=== 场景E：commitIndex 与 lastApplied 分工 ===")
	states := [][2]int{{2, 0}, {4, 2}, {4, 4}}
	for i, s := range states {
		fmt.Printf("  t%d commitIndex=%d lastApplied=%d → lastApplied<=commitIndex：%v\n", i, s[0], s[1], s[1] <= s[0])
	}
}

func main() {
	scenarioBacktrack()
	scenarioCommit()
	scenarioMatching()
	scenarioThroughput()
	scenarioApply()
}
