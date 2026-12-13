// 原理版：把「一个共享 Product 实体」拆开算账。
// 跑法：go run .   （纯标准库，不需要任何中间件）
package main

import (
	"fmt"
	"sort"
)

// usedBy 返回某个上下文实际读到的字段集合。
func usedBy(ctx string) map[string]bool {
	s := map[string]bool{}
	for f, cs := range fields {
		for _, c := range cs {
			if c == ctx {
				s[f] = true
			}
		}
	}
	return s
}

// jaccard 是两个字段集合的交集大小除以并集大小：重叠度，0 完全不同，1 完全一样。
func jaccard(a, b map[string]bool) float64 {
	inter, union := 0, 0
	for f := range a {
		if b[f] {
			inter++
		}
	}
	union = len(a) + len(b) - inter
	return float64(inter) / float64(union)
}

func main() {
	total := len(fields)
	fmt.Println("=== 1 被几个上下文使用 ===")
	buckets := map[int][]string{}
	for f, cs := range fields {
		buckets[len(cs)] = append(buckets[len(cs)], f)
	}
	for _, n := range []int{4, 3, 2, 1} {
		fs := buckets[n]
		sort.Strings(fs)
		fmt.Printf("被 %d 个用: %2d 个 (%3.0f%%) %v\n", n, len(fs), 100*float64(len(fs))/float64(total), fs)
	}

	fmt.Println("\n=== 2 每个上下文用到多少 ===")
	sum := 0
	for _, c := range contexts {
		n := len(usedBy(c))
		sum += n
		fmt.Printf("%-10s %2d/%d (%3.0f%%)，%2d 个与它无关\n", c, n, total, 100*float64(n)/float64(total), total-n)
	}
	fmt.Printf("平均 %.2f/%d\n", float64(sum)/float64(len(contexts)), total)

	fmt.Println("\n=== 3 两两重叠 Jaccard ===")
	for i := 0; i < len(contexts); i++ {
		for j := i + 1; j < len(contexts); j++ {
			a, b := usedBy(contexts[i]), usedBy(contexts[j])
			fmt.Printf("%-10s ∩ %-10s %.2f\n", contexts[i], contexts[j], jaccard(a, b))
		}
	}
}
