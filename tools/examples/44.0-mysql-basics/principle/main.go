// 44.0 原理版：不用数据库，用内存里的 10 万行看「索引为什么快」。
// 数据库的索引是一棵排好序的 B+ 树；这里用「排好序的数组 + 二分查找」近似它，
// 和「一行行扫过去」的全表扫描对比，量出差距。
package main

import (
	"fmt"
	"math/rand"
	"sort"
	"time"
)

type row struct {
	userID int
	amount int
}

func main() {
	// ── 第一部分：8 行小表，二分的每一步都可以手算 ──
	small := []row{
		{3, 900}, {7, 100}, {11, 300}, {42, 500},
		{42, 800}, {42, 200}, {55, 400}, {90, 600},
	}
	fmt.Println("小表（已按 user_id 排好序，行号 0 到 7）：")
	for i, r := range small {
		fmt.Printf("  行%d: user_id=%2d amount=%d\n", i, r.userID, r.amount)
	}
	target := 42
	lo, hi := 0, len(small)
	step := 1
	for lo < hi {
		mid := (lo + hi) / 2
		if small[mid].userID >= target {
			fmt.Printf("  二分第 %d 步: lo=%d hi=%d mid=%d → 行%d 的 user_id=%d ≥ %d，往左半段收 hi=%d\n",
				step, lo, hi, mid, mid, small[mid].userID, target, mid)
			hi = mid
		} else {
			fmt.Printf("  二分第 %d 步: lo=%d hi=%d mid=%d → 行%d 的 user_id=%d < %d，往右半段收 lo=%d\n",
				step, lo, hi, mid, mid, small[mid].userID, target, mid+1)
			lo = mid + 1
		}
		step++
	}
	first, n := lo, 0
	for first+n < len(small) && small[first+n].userID == target {
		n++
	}
	fmt.Printf("  定位到第 %d 行起连续 %d 行命中 user_id=%d\n\n", first, n, target)

	// ── 第二部分：10 万行，全表扫描 vs 建索引后二分 ──
	rng := rand.New(rand.NewSource(42))
	rows := make([]row, 100000)
	for i := range rows {
		rows[i] = row{userID: rng.Intn(1000) + 1, amount: rng.Intn(50000)}
	}

	start := time.Now()
	lin := 0
	for i := range rows {
		if rows[i].userID == 42 {
			lin++
		}
	}
	linTime := time.Since(start)

	start = time.Now()
	idx := make([]int, len(rows)) // 索引：只存「user_id 排序后指向第几行」的行号
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return rows[idx[a]].userID < rows[idx[b]].userID })
	buildTime := time.Since(start)

	start = time.Now()
	lo, hi = 0, len(idx)
	steps := 0
	for lo < hi {
		mid := (lo + hi) / 2
		if rows[idx[mid]].userID >= 42 {
			hi = mid
		} else {
			lo = mid + 1
		}
		steps++
	}
	bin := 0
	for ; lo+bin < len(idx) && rows[idx[lo+bin]].userID == 42; bin++ {
	}
	binTime := time.Since(start)

	fmt.Printf("10 万行：全表扫描扫了 100000 行，命中 %d 行，耗时 %v\n", lin, linTime)
	fmt.Printf("10 万行：建索引（排序一次）耗时 %v；之后每次查询二分 %d 步定位，命中 %d 行，耗时 %v\n",
		buildTime, steps, bin, binTime)
	fmt.Println("（建一次索引的钱，摊给之后成千上万次查询；数据库的 B+ 树就是把这个思路搬到了磁盘页上）")
}
