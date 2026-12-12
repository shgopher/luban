// 原理版：不连数据库、不用第三方库，40 行左右把 IVF 的「漏召回」算给你看。
// 6 条文档、2 个簇、1 条边界查询；距离用平方欧氏距离，省掉开方，手算能对上。
package main

import (
	"fmt"
	"sort"
)

type doc struct {
	name string
	x, y float64
}

var docs = []doc{
	{"手机电池", 1.0, 0.0},
	{"快充充电器", 0.9, 0.1},
	{"露营帐篷", 0.0, 1.0},
	{"户外防晒衣", 0.1, 0.9},
	{"充电宝", 0.8, 0.2},
	{"户外水壶", 0.2, 0.8},
}

// d2 是平方欧氏距离：(x1-x2)^2 + (y1-y2)^2，越小越近。
func d2(a, b doc) float64 {
	dx, dy := a.x-b.x, a.y-b.y
	return dx*dx + dy*dy
}

// topK 只在 pool 给出的下标里找最近的 k 条，这就是「先看候选再精排」。
func topK(q doc, pool []int, k int) []int {
	idx := append([]int{}, pool...)
	sort.Slice(idx, func(i, j int) bool { return d2(q, docs[idx[i]]) < d2(q, docs[idx[j]]) })
	if len(idx) > k {
		idx = idx[:k]
	}
	return idx
}

func main() {
	q := doc{"边界查询：手机没电", 0.55, 0.45}
	all := []int{0, 1, 2, 3, 4, 5}
	fmt.Println("查询：", q.name, "坐标", q.x, q.y)
	for i, d := range docs {
		fmt.Printf("d%d %-12s d2=%.3f\n", i+1, d.name, d2(q, d))
	}
	truth := topK(q, all, 3)
	fmt.Print("暴力 top3：")
	for _, i := range truth {
		fmt.Printf(" d%d", i+1)
	}
	fmt.Println()

	c0, c1 := doc{name: "数码簇心", x: 0.9, y: 0.1}, doc{name: "户外簇心", x: 0.1, y: 0.9}
	var b0, b1 []int
	for i, d := range docs {
		if d2(d, c0) <= d2(d, c1) {
			b0 = append(b0, i)
		} else {
			b1 = append(b1, i)
		}
	}
	fmt.Printf("簇0（离查询更近，d2=%.3f）：%v  簇1（d2=%.3f）：%v\n",
		d2(q, c0), b0, d2(q, c1), b1)

	for _, nprobe := range []int{1, 2} {
		cand := append([]int{}, b0...)
		if nprobe == 2 {
			cand = append(cand, b1...)
		}
		got := topK(q, cand, 3)
		hit := 0
		for _, t := range truth {
			for _, g := range got {
				if t == g {
					hit++
				}
			}
		}
		fmt.Printf("nprobe=%d 候选=%d top3=", nprobe, len(cand))
		for _, i := range got {
			fmt.Printf("d%d ", i+1)
		}
		fmt.Printf(" recall@3=%.1f%%\n", 100*float64(hit)/3)
	}
}
