package main

import (
	"fmt"
	"math/bits"
)

func quorum(n int) int { return n/2 + 1 }

// 枚举旧/新配置的所有多数派，找一对交集为空的反例
func disjoint(oldN, newN int) (int, int, bool) {
	for a := 1; a < 1<<oldN; a++ {
		if bits.OnesCount(uint(a)) != quorum(oldN) {
			continue
		}
		for b := 1; b < 1<<newN; b++ {
			if bits.OnesCount(uint(b)) != quorum(newN) {
				continue
			}
			if a&b == 0 {
				return a, b, false
			}
		}
	}
	return 0, 0, true
}

func show(mask int) string {
	s := "{"
	for i := 0; i < 7; i++ {
		if mask&(1<<i) != 0 {
			s += string(rune('A'+i))
		}
	}
	return s + "}"
}

func main() {
	for _, c := range [][2]int{{3, 4}, {3, 5}, {4, 5}, {5, 7}} {
		a, b, ok := disjoint(c[0], c[1])
		ex := "—"
		if !ok {
			ex = show(a) + "∩" + show(b)
		}
		fmt.Printf("%d→%d qold=%d qnew=%d 必相交=%v 反例=%s\n",
			c[0], c[1], quorum(c[0]), quorum(c[1]), ok, ex)
	}
}
