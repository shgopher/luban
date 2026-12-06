package main

// queensPruned 边放边查冲突，冲突就砍掉整棵子树。
// 三个 bool 数组分别管「同列」「主对角」「副对角」，判定 O(1)，所以剪枝本身几乎不花钱。
func queensPruned(n int) (nodes, sols int) {
	cols := make([]bool, n)
	d1 := make([]bool, 2*n) // 主对角：row+col 恒定
	d2 := make([]bool, 2*n) // 副对角：row-col+n 恒定
	var rec func(row int)
	rec = func(row int) {
		nodes++
		if row == n {
			sols++
			return
		}
		for c := 0; c < n; c++ {
			if cols[c] || d1[row+c] || d2[row-c+n] {
				continue // 剪枝点：这一句砍掉的不是一格，是一整棵子树
			}
			cols[c], d1[row+c], d2[row-c+n] = true, true, true
			rec(row + 1)
			cols[c], d1[row+c], d2[row-c+n] = false, false, false
		}
	}
	rec(0)
	return
}

// queensNaive 只枚举「每行恰好一个皇后」的全排列，放到最后一行才校验冲突。
// 冲突判定晚了 n 层，等价于不剪枝。
func queensNaive(n int) (leaves, sols int) {
	perm := make([]int, n)
	used := make([]bool, n)
	var rec func(row int)
	rec = func(row int) {
		if row == n {
			leaves++
			ok := true
			for i := 0; i < n && ok; i++ {
				for j := i + 1; j < n; j++ {
					if perm[i]-perm[j] == i-j || perm[i]-perm[j] == j-i {
						ok = false
						break
					}
				}
			}
			if ok {
				sols++
			}
			return
		}
		for c := 0; c < n; c++ {
			if !used[c] {
				used[c], perm[row] = true, c
				rec(row + 1)
				used[c] = false
			}
		}
	}
	rec(0)
	return
}
