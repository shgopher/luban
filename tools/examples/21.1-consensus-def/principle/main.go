// 21.1 原理版：把三条性质与多数派相交跑出来。
// 纯 Go、无网络、无第三方依赖：给定一组节点的决定，逐条判定三性质；
// 再穷举两个多数派的交集，验证 2f+1 / 3f+1 的算术。
package main

import "fmt"

// execution 是一次共识执行的观测结果。
type execution struct {
	proposals map[string]int // 节点 -> 它提过的值
	decisions map[string]int // 节点 -> 它最终决定的值（缺席表示没决定）
	correct   []string       // 被认为正确的节点
}

// 一致性：任意两个正确节点的决定必须相同。
func agreement(e execution) (bool, string) {
	var first *int
	for _, n := range e.correct {
		v, ok := e.decisions[n]
		if !ok {
			continue
		}
		if first == nil {
			x := v
			first = &x
		} else if *first != v {
			return false, fmt.Sprintf("%s 决定 %d，与 %d 冲突", n, v, *first)
		}
	}
	return true, "正确节点之间没有两个不同的决定"
}

// 有效性：决定的值必须有人提过。
func validity(e execution) (bool, string) {
	proposed := map[int]bool{}
	for _, v := range e.proposals {
		proposed[v] = true
	}
	for n, v := range e.decisions {
		if !proposed[v] {
			return false, fmt.Sprintf("%s 决定 %d，但没人提过", n, v)
		}
	}
	return true, "每个决定值都能在某个提案里找到"
}

// 终止性：每个正确节点最终都要决定。
func termination(e execution) (bool, string) {
	for _, n := range e.correct {
		if _, ok := e.decisions[n]; !ok {
			return false, fmt.Sprintf("%s 还没决定", n)
		}
	}
	return true, "每个正确节点都决定了"
}

func check(label string, e execution) {
	a, ar := agreement(e)
	v, vr := validity(e)
	t, tr := termination(e)
	fmt.Printf("%s：一致性=%v(%s) 有效性=%v(%s) 终止性=%v(%s)\n", label, a, ar, v, vr, t, tr)
}

// subsets 返回从 0..n-1 里取 k 个的所有组合（用字母 A、B、C… 表示节点）。
func subsets(n, k int, cur []int, start int, out *[][]int) {
	if len(cur) == k {
		cp := append([]int{}, cur...)
		*out = append(*out, cp)
		return
	}
	for i := start; i < n; i++ {
		subsets(n, k, append(cur, i), i+1, out)
	}
}

// minIntersect 穷举所有两个大小为 q 的集合，返回最小交集大小。
func minIntersect(n, q int) int {
	var all [][]int
	subsets(n, q, []int{}, 0, &all)
	min := q + 1
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			cnt := 0
			for _, x := range all[i] {
				for _, y := range all[j] {
					if x == y {
						cnt++
					}
				}
			}
			if cnt < min {
				min = cnt
			}
		}
	}
	return min
}

func quorum(label string, n, f, q int) {
	inter := minIntersect(n, q)
	fmt.Printf("%s：n=%d f=%d q=%d → 任意两个多数派最小交集=%d（崩溃模型需≥1，拜占庭需≥f+1=%d）\n",
		label, n, f, q, inter, f+1)
}

func main() {
	fmt.Println("== 三条性质：同一份观测，换一个条件就破一条 ==")
	ok := execution{
		proposals: map[string]int{"A": 1, "B": 1, "C": 1},
		decisions: map[string]int{"A": 1, "B": 1, "C": 1},
		correct:   []string{"A", "B", "C"},
	}
	check("正常执行  ", ok)

	split := execution{
		proposals: map[string]int{"A": 0, "B": 1},
		decisions: map[string]int{"A": 0, "B": 1},
		correct:   []string{"A", "B"},
	}
	check("脑裂执行  ", split)

	invalid := execution{
		proposals: map[string]int{"A": 1},
		decisions: map[string]int{"A": 0, "B": 0},
		correct:   []string{"A", "B"},
	}
	check("返回默认值", invalid)

	stall := execution{
		proposals: map[string]int{"A": 1},
		decisions: map[string]int{},
		correct:   []string{"A", "B", "C"},
	}
	check("永远不决定", stall)

	fmt.Println("== 多数派相交：崩溃 2f+1 与拜占庭 3f+1 ==")
	quorum("崩溃 f=1", 3, 1, 2)
	quorum("崩溃 f=2", 5, 2, 3)
	quorum("拜占庭 f=1", 4, 1, 3)
	quorum("拜占庭 f=2", 7, 2, 5)
	fmt.Println("结论：崩溃模型交集≥1 保证已提交条目被下一个多数派看到；拜占庭交集≥f+1 保证交集里有诚实节点。")
}
