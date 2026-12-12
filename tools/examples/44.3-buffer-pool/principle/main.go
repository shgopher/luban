// 缓冲池淘汰原理版：纯 Go、零依赖，go run main.go 直接跑。
// 回答一个问题：同样 4 个页框，普通 LRU 和「只读过一次的页优先淘汰」的策略，
// 遇到「热页反复读 + 插一次顺序扫描」时，谁保得住热页。
// 访问序列是手写的，能拿纸笔走一遍，输出和手算逐位对得上。
package main

import "fmt"

// touch: 把页 p 挪到 order 前端（前端 = 最近访问），其余顺序不变。
func touch(order []int, p int) []int {
	for i, v := range order {
		if v == p {
			out := append([]int{p}, order[:i]...)
			return append(out, order[i+1:]...)
		}
	}
	return order
}

// lru: 命中就挪到前端；miss 且池满，淘汰最久没用的（末尾那个）。
func lru(capacity int, seq []int) (hits, misses int) {
	order := []int{} // 前端最新，末尾最旧
	in := map[int]bool{}
	for _, p := range seq {
		if in[p] {
			hits++
			order = touch(order, p)
			continue
		}
		misses++
		if len(order) == capacity {
			victim := order[len(order)-1]
			in[victim] = false
			order = order[:len(order)-1]
		}
		order = append([]int{p}, order...)
		in[p] = true
	}
	return hits, misses
}

// lruK: reads 记每个页被读过的次数；次数 < k 的算「冷页」。
// 淘汰时优先挑最旧的冷页，从而保护被反复读的热页；没有冷页才淘汰最旧页。
func lruK(capacity, k int, seq []int) (hits, misses int) {
	order := []int{}
	reads := map[int]int{}
	for _, p := range seq {
		if _, ok := reads[p]; ok {
			hits++
			reads[p]++
			order = touch(order, p)
			continue
		}
		misses++
		if len(order) == capacity {
			victim := len(order) - 1 // 默认淘汰最旧
			for i := len(order) - 1; i >= 0; i-- {
				if reads[order[i]] < k { // 从旧到新找一个冷页
					victim = i
					break
				}
			}
			v := order[victim]
			delete(reads, v)
			order = append(order[:victim], order[victim+1:]...)
		}
		order = append([]int{p}, order...)
		reads[p] = 1
	}
	return hits, misses
}

func main() {
	// 1、2 是热页（反复读 6 次）；3、4、5、6 是一次顺序扫描的 4 个新页；末尾再读热页。
	seq := []int{1, 2, 1, 2, 1, 2, 3, 4, 5, 6, 1, 2, 1, 2}
	cap := 4
	h1, m1 := lru(cap, seq)
	h2, m2 := lruK(cap, 2, seq)
	fmt.Printf("访问序列: %v\n页框容量: %d\n\n", seq, cap)
	fmt.Printf("LRU    命中=%d miss=%d 命中率=%.1f%%\n", h1, m1, 100*float64(h1)/float64(len(seq)))
	fmt.Printf("冷热LRU 命中=%d miss=%d 命中率=%.1f%%\n", h2, m2, 100*float64(h2)/float64(len(seq)))
	fmt.Printf("\n磁盘 IO（每次 miss 读 1 页×16KB）:\n")
	fmt.Printf("LRU     %d miss => %d KB\n", m1, m1*16)
	fmt.Printf("冷热LRU %d miss => %d KB\n", m2, m2*16)
}
