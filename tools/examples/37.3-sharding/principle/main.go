package main

import (
	"fmt"
	"hash/crc32"
	"sort"
)

const keyCount = 1_000_000 // 100 万个 key，模拟用户 ID 的哈希值

// 方案 A：取模路由 bucket = hash % n
func modRoute(h uint32, n int) int { return int(h % uint32(n)) }

// 方案 B：一致性哈希 + 虚拟节点
type ring struct {
	points []uint32 // 环上的哈希位置，升序
	owner  []int    // 每个位置归属的物理节点
}

func newRing(nodes, vnodes int) *ring {
	type p struct {
		h uint32
		n int
	}
	all := make([]p, 0, nodes*vnodes)
	for n := 0; n < nodes; n++ {
		for v := 0; v < vnodes; v++ {
			// 虚拟节点名 "node-<n>#<v>"，哈希后散布到环上
			h := crc32.ChecksumIEEE([]byte(fmt.Sprintf("node-%d#%d", n, v)))
			all = append(all, p{h, n})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].h < all[j].h })
	r := &ring{}
	for _, x := range all {
		r.points = append(r.points, x.h)
		r.owner = append(r.owner, x.n)
	}
	return r
}

// 顺时针找第一个 >= h 的虚拟节点
func (r *ring) get(h uint32) int {
	i := sort.Search(len(r.points), func(i int) bool { return r.points[i] >= h })
	if i == len(r.points) {
		i = 0
	}
	return r.owner[i]
}

// 统计从 oldN 扩到 newN 时，搬家的 key 占比
func movedMod(hashes []uint32, oldN, newN int) float64 {
	moved := 0
	for _, h := range hashes {
		if modRoute(h, oldN) != modRoute(h, newN) {
			moved++
		}
	}
	return float64(moved) / float64(len(hashes)) * 100
}

func movedRing(hashes []uint32, oldN, newN, vnodes int) float64 {
	a, b := newRing(oldN, vnodes), newRing(newN, vnodes)
	moved := 0
	for _, h := range hashes {
		if a.get(h) != b.get(h) {
			moved++
		}
	}
	return float64(moved) / float64(len(hashes)) * 100
}

// 各物理节点的负载占比，用来判断"分布是否均匀"
func loadSpread(hashes []uint32, r *ring, nodes int) (min, max float64) {
	cnt := make([]int, nodes)
	for _, h := range hashes {
		cnt[r.get(h)]++
	}
	min, max = 100, 0
	for _, c := range cnt {
		share := float64(c) / float64(len(hashes)) * 100
		if share < min {
			min = share
		}
		if share > max {
			max = share
		}
	}
	return
}

// 跨片分页：每片必须取 offset+limit 条，归并后只留 limit 条
func pageAmplification(shards, offset, limit int) (perShard, total int, amp float64) {
	perShard = offset + limit
	total = shards * perShard
	return perShard, total, float64(total) / float64(limit)
}

func main() {
	// 固定种子：用 crc32 生成 100 万个稳定的 key 哈希
	hashes := make([]uint32, keyCount)
	for i := 0; i < keyCount; i++ {
		hashes[i] = crc32.ChecksumIEEE([]byte(fmt.Sprintf("user-%d", i)))
	}

	fmt.Println("== 扩容搬家比例（100 万 key 实测）==")
	fmt.Printf("%-10s %-14s %-18s %-14s\n", "扩容", "取模搬家", "一致性哈希(100vn)", "理论值")
	for _, c := range []struct{ old, new int }{{4, 5}, {4, 8}, {8, 9}, {8, 16}} {
		m := movedMod(hashes, c.old, c.new)
		ch := movedRing(hashes, c.old, c.new, 100)
		theory := ""
		if c.new == c.old+1 {
			theory = fmt.Sprintf("%.1f%%", float64(c.old)/float64(c.new)*100)
		} else if c.new == 2*c.old {
			theory = "50.0%"
		}
		fmt.Printf("%d→%-8d %-14s %-18s %-14s\n", c.old, c.new,
			fmt.Sprintf("%.2f%%", m), fmt.Sprintf("%.2f%%", ch), theory)
	}

	fmt.Println("\n== 虚拟节点数对分布均匀度的影响（4 节点，100 万 key）==")
	for _, vn := range []int{1, 10, 100, 1000} {
		r := newRing(4, vn)
		mn, mx := loadSpread(hashes, r, 4)
		fmt.Printf("  %5d 虚拟节点/台 → 单节点负载 %.1f%% ~ %.1f%%，最大/均值 = %.2fx\n",
			vn, mn, mx, mx/25.0)
	}

	fmt.Println("\n== 跨片分页的放大倍数（8 片、每页 20 条）==")
	for _, offset := range []int{40, 200, 1000, 10000} {
		per, total, amp := pageAmplification(8, offset, 20)
		fmt.Printf("  offset=%-6d → 每片取 %5d 条，8 片共 %6d 条，只为返回 20 条，放大 %8.1f 倍\n",
			offset, per, total, amp)
	}
}
