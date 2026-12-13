// 原理版：两个服务各自持有一部分数据，演示「各取第 p 页」与「各取前 p*size 再归并」的差别。
// 固定输入 (r*7)%20<12 决定归属，不带随机数，跨机器逐字一致。
package main

import (
	"fmt"
	"sort"
	"strings"
)

type item struct {
	rank int // 越小越新，全局排序键
}

func load() (a, b []item) {
	for r := 1; r <= 200; r++ {
		if (r*7)%20 < 12 {
			a = append(a, item{rank: r})
		} else {
			b = append(b, item{rank: r})
		}
	}
	return a, b
}

// 第 p 页：先跳过 (p-1)*size 条，再取 size 条。
func pageOf(xs []item, p, size int) []item {
	start := (p - 1) * size
	if start >= len(xs) {
		return nil
	}
	end := start + size
	if end > len(xs) {
		end = len(xs)
	}
	return xs[start:end]
}

// 归并：把两路已经排序的结果合在一起，按 rank 重排，再取前 k 条。
func mergeTake(a, b []item, k int) []item {
	all := append(append([]item{}, a...), b...)
	sort.Slice(all, func(i, j int) bool { return all[i].rank < all[j].rank })
	if len(all) > k {
		all = all[:k]
	}
	return all
}

func ranks(xs []item) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = fmt.Sprint(x.rank)
	}
	return strings.Join(s, ",")
}

func main() {
	a, b := load()
	truthAll := mergeTake(a, b, len(a)+len(b))
	const size = 10

	fmt.Println("=== 跨服务分页：naive（各服务取第 p 页）vs 正确（各服务取前 p*size 再归并）===")
	fmt.Printf("%-4s %-38s %-38s %-8s\n", "页", "正确（全局 rank）", "naive 结果", "命中率")
	for p := 1; p <= 5; p++ {
		truth := pageOf(truthAll, p, size)
		naive := mergeTake(pageOf(a, p, size), pageOf(b, p, size), size)
		want := map[int]bool{}
		for _, x := range truth {
			want[x.rank] = true
		}
		hit := 0
		for _, x := range naive {
			if want[x.rank] {
				hit++
			}
		}
		fmt.Printf("%-4d %-38s %-38s %-8s\n", p, ranks(truth), ranks(naive),
			fmt.Sprintf("%d%%", hit*100/len(truth)))
	}

	fmt.Println("\n=== 修好的代价：每页要拉多少条 ===")
	for p := 1; p <= 5; p++ {
		fmt.Printf("第 %d 页：naive 拉 %2d 条（每服务 %d），正确拉 %3d 条（每服务 %d）\n",
			p, 2*size, size, 2*p*size, p*size)
	}
}
