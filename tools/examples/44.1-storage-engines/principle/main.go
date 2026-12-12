// 原理版：把「点查要访问几个页 / 几层」数出来，不依赖任何数据库。
// go run main.go 即可跑；数字能用手算对上。
package main

import (
	"fmt"
	"sort"
)

// btreeHeight: B+ 树一个内部页能放 fanout 个子指针。
// 装 n 个 key，需要的层数 = 从 1 开始，每乘一次 fanout 数一层，直到装得下 n。
func btreeHeight(n, fanout int) int {
	pages := 1 // 第 1 层：根（也是叶子）
	levels := 1
	for pages < n {
		pages *= fanout // 再加一层，可容纳的叶子数乘 fanout
		levels++
	}
	return levels // 点查从根走到叶，访问页数 = 层数
}

// lsmLayers: LSM 的点查从新到旧逐层找；命中即停，未命中查遍所有层。
// 每层内部有序，用二分（sort.SearchInts）判断是否含 key。
func lsmLayers(levels [][]int, k int) int {
	for i, sorted := range levels {
		p := sort.SearchInts(sorted, k)
		if p < len(sorted) && sorted[p] == k {
			return i + 1 // 第 i+1 层命中
		}
	}
	return len(levels) // 未命中：查遍每一层
}

func main() {
	// B+ 树：100 万个 key，一个内部页放 100 个子指针（真实 InnoDB 是几百）。
	fmt.Println("B+树 点查访问的页数（根->叶）：")
	for _, n := range []int{100, 10000, 1000000} {
		fmt.Printf("  %7d 个 key, fanout=100 -> 读 %d 页\n", n, btreeHeight(n, 100))
	}

	// LSM：三层，每层有序（新 -> 旧）。
	l0 := []int{90, 100}        // 最新
	l1 := []int{50, 60, 70, 80}
	l2 := []int{10, 20, 30, 40}
	levels := [][]int{l0, l1, l2}
	fmt.Println("LSM 点查查的层数（L0->L2）：")
	for _, k := range []int{20, 70, 95} {
		fmt.Printf("  key=%-3d -> 查 %d 层\n", k, lsmLayers(levels, k))
	}
	fmt.Printf("  未命中 key=95 -> 查 %d 层（全部）\n", lsmLayers(levels, 95))
}
