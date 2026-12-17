package main

import "fmt"

// quorum 返回 n 个成员里达成多数派所需的最小票数：向下取整 n/2 再加 1。
func quorum(n int) int { return n/2 + 1 }

func main() {
	fmt.Println("—— 成员数与容错 ——")
	for _, c := range [][2]int{
		{3, 3}, {3, 2}, {3, 1},
		{5, 5}, {5, 3}, {5, 2},
		{2, 2}, {2, 1},
		{4, 3}, {4, 2},
	} {
		n, alive := c[0], c[1]
		q := quorum(n)
		verdict := "可以读写"
		if alive < q {
			verdict = "没有多数派，读写都被拒"
		}
		fmt.Printf("成员=%d quorum=%d 存活=%d 容忍坏=%d -> %s\n",
			n, q, alive, n-q, verdict)
	}

	fmt.Println("—— 网络分区：每个分区只按自己看得见的成员算票 ——")
	for _, p := range []struct {
		n      int
		groups []int
	}{
		{3, []int{2, 1}},
		{5, []int{3, 2}},
		{5, []int{2, 2, 1}},
	} {
		q := quorum(p.n)
		fmt.Printf("%d 台分成 %v（quorum=%d）：", p.n, p.groups, q)
		for i, size := range p.groups {
			if i > 0 {
				fmt.Print(" / ")
			}
			if size >= q {
				fmt.Printf("%d 台一侧可读写", size)
			} else {
				fmt.Printf("%d 台一侧拒绝", size)
			}
		}
		fmt.Println()
	}
}