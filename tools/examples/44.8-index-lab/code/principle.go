// 44.8 原理版：只用叶子页 + 哈希桶，看同为 7 个键时等值和范围各走几步。
// 跑法：go run tools/examples/44.8-index-lab/code/principle.go
package main

import "fmt"

const pageSize = 3

type leaf struct {
	keys []int
	next int // 相邻叶子的页号，-1 表示链尾
}

func main() {
	// B+ 树的叶子：键有序，页与页用 next 串成单向链。
	pages := []leaf{
		{[]int{10, 20, 30}, 1},
		{[]int{40, 50, 60}, 2},
		{[]int{70}, -1},
	}
	// 哈希目录：键对 7 取模得桶号，桶里直接放键；桶之间没有顺序。
	buckets := make([]int, 7)
	for _, p := range pages {
		for _, k := range p.keys {
			buckets[k%7] = k
		}
	}
	fmt.Println("B+树叶子页（每页最多 3 键）:", pages)
	fmt.Println("哈希桶（桶号 = 键 % 7）:", buckets)

	// 等值 40：先看每页最大键定位到页 1，再在页内顺序比较。
	target := 40
	pi := 0
	for pi < len(pages) && target > pages[pi].keys[len(pages[pi].keys)-1] {
		pi++
	}
	found := -1
	for _, k := range pages[pi].keys {
		if k == target {
			found = k
		}
	}
	fmt.Printf("B+树等值 %d：落到页 %d，命中 %d\n", target, pi, found)

	// 范围 (25,65]：定位到页 1 后顺着 next 往右走，不回头、不比较前面页。
	lo, hi := 25, 65
	pi, scanned, got := 0, 0, []int{}
	for pi >= 0 && pages[pi].keys[0] <= hi {
		scanned++
		for _, k := range pages[pi].keys {
			if k >= lo && k <= hi {
				got = append(got, k)
			}
		}
		pi = pages[pi].next
	}
	fmt.Printf("B+树范围 (%d,%d]：%v，只扫 %d 个叶子页\n", lo, hi, got, scanned)

	// 哈希等值：一次取模直接落桶；桶的顺序与键的大小无关。
	fmt.Printf("哈希等值 %d：桶 %d = %d，一步定位\n", target, target%7, buckets[target%7])
	// 同样的范围在哈希目录里没有区间可走：命中键散落在互不相邻的桶里。
	used := make([]bool, len(buckets))
	for _, k := range got {
		used[k%7] = true
	}
	count := 0
	for _, u := range used {
		if u {
			count++
		}
	}
	fmt.Printf("哈希范围 (%d,%d]：命中键散落在 %d 个桶（共 %d 个），桶间无序，只能全扫\n",
		lo, hi, count, len(buckets))
}
