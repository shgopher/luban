package main

import "slices"

// greedyKnap 按「单位重量价值」从高到低装，装不下就跳过。
// 注意：装不下时它不会回头换掉已装的，这正是贪心失效的根源。
func greedyKnap(w, v []int, capacity int) int {
	idx := make([]int, len(w))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		l, r := v[a]*w[b], v[b]*w[a] // 交叉相乘比较 v/w，避免浮点误差
		if l != r {
			return r - l // 降序
		}
		return 0
	})
	total := 0
	for _, i := range idx {
		if w[i] <= capacity {
			capacity -= w[i]
			total += v[i]
		}
	}
	return total
}

// ============ 区间调度：三种贪心键 ============
type iv struct{ s, e int }

func maxNonOverlap(x []iv, key func(iv) int) int {
	y := slices.Clone(x)
	slices.SortFunc(y, func(a, b iv) int { return key(a) - key(b) })
	cnt, last := 0, -1
	for _, t := range y {
		if t.s >= last {
			cnt++
			last = t.e
		}
	}
	return cnt
}
