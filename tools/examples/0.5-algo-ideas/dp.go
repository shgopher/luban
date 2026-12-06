package main

// knapDP 一维滚动数组，dp[c] = 容量 c 下能装的最大价值。
// 容量必须倒序：正序会让同一件物品被装多次（那就变成了完全背包）。
func knapDP(w, v []int, capacity int) int {
	dp := make([]int, capacity+1)
	for i := range w {
		for c := capacity; c >= w[i]; c-- {
			if cand := dp[c-w[i]] + v[i]; cand > dp[c] {
				dp[c] = cand
			}
		}
	}
	return dp[capacity]
}
