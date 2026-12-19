// 原理版：2 个簇、6 条二维向量，手算 IVF 的 nprobe 怎么换 recall。
// 不连任何数据库，纯 Go 标准库；数字全部能手算对上。
package main

import (
	"fmt"
	"math"
	"sort"
)

type vec struct{ x, y float64 }

// dist 欧氏距离：两点之间的直线距离，就是勾股定理。
func dist(a, b vec) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

// topK 在候选里按距离升序取前 k 条。
func topK(q vec, docs map[int]vec, ids []int, k int) []int {
	sort.Slice(ids, func(i, j int) bool { return dist(q, docs[ids[i]]) < dist(q, docs[ids[j]]) })
	if len(ids) > k {
		ids = ids[:k]
	}
	return ids
}

func main() {
	centers := []vec{{0, 0}, {4, 0}} // 簇心 A=(0,0)，B=(4,0)
	docs := map[int]vec{
		1: {1, 0}, 2: {0, 2}, 3: {1, 2},
		4: {4, 0}, 5: {3.5, 0}, 6: {5, 0},
	}
	q := vec{1.5, 0}
	const k = 2

	// 1) 每条文档分到最近的簇心，得到倒排列表（簇 -> 文档 id）。
	lists := make([][]int, len(centers))
	for id, v := range docs {
		best, bestD := 0, math.Inf(1)
		for ci, c := range centers {
			if d := dist(v, c); d < bestD {
				best, bestD = ci, d
			}
		}
		lists[best] = append(lists[best], id)
	}
	for i := range lists {
		sort.Ints(lists[i])
	}

	// 2) 查询先比簇心，决定先扫哪个簇。
	order := []int{0, 1}
	sort.Slice(order, func(i, j int) bool {
		return dist(q, centers[order[i]]) < dist(q, centers[order[j]])
	})
	fmt.Printf("查询 q=(%.1f,%.1f)\n", q.x, q.y)
	fmt.Printf("q 到簇心距离：A=%.3f  B=%.3f → 最近簇=%c\n",
		dist(q, centers[0]), dist(q, centers[1]), 'A'+rune(order[0]))

	truth := topK(q, docs, []int{1, 2, 3, 4, 5, 6}, k)
	fmt.Printf("暴力 top-%d（全量 6 条）：%v\n", k, truth)

	// 3) nprobe 从 1 到 2：扫描前 nprobe 个簇，算 recall。
	for nprobe := 1; nprobe <= len(centers); nprobe++ {
		var cand []int
		for _, ci := range order[:nprobe] {
			cand = append(cand, lists[ci]...)
		}
		got := topK(q, docs, cand, k)
		hit := 0
		for _, id := range got {
			for _, t := range truth {
				if id == t {
					hit++
				}
			}
		}
		fmt.Printf("nprobe=%d 扫描 %d 条 → 返回 %v  recall@%d=%d/%d=%.3f\n",
			nprobe, len(cand), got, k, hit, len(truth), float64(hit)/float64(len(truth)))
	}
}
