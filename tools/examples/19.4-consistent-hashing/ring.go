package main

import (
	"fmt"
	"sort"
)

type token struct {
	h     uint64 // token 在环上的位置
	owner int    // 它属于哪个物理节点
}

func hash(s string) uint64 {
	var h uint64 = 1469598103934665603 // FNV-1a 的起点
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	// splitmix64 finalizer：把「只差后缀」的 token 打散，避免聚簇
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func ring(nodes, vnodes int) []token {
	var ts []token
	for n := 0; n < nodes; n++ {
		for v := 0; v < vnodes; v++ {
			ts = append(ts, token{hash(fmt.Sprintf("node-%d#%d", n, v)), n})
		}
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].h < ts[j].h })
	return ts
}

func owner(ts []token, key string) int {
	h := hash(key)
	i := sort.Search(len(ts), func(i int) bool { return ts[i].h >= h })
	if i == len(ts) { // 走过环尾就绕回环首
		i = 0
	}
	return ts[i].owner
}

func main() {
	const keys = 100000
	a := ring(3, 1)
	var load [3]int
	for i := 0; i < keys; i++ {
		load[owner(a, fmt.Sprintf("key-%d", i))]++
	}
	fmt.Printf("3 节点 × 1 token：负载份额 %d/%d/%d\n", load[0], load[1], load[2])

	b := ring(4, 1)
	moved := 0
	for i := 0; i < keys; i++ {
		k := fmt.Sprintf("key-%d", i)
		if owner(a, k) != owner(b, k) {
			moved++
		}
	}
	fmt.Printf("增加第 4 个节点：迁移 %.1f%% 的 key（理想 25%%）\n", float64(moved)*100/keys)
}
