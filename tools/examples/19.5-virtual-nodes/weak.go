package main

import (
	"fmt"
	"sort"
)

// 故意不加 splitmix64 finalizer 的 FNV-1a：模拟弱哈希
func weakHash(s string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

type ring struct{ toks []uint64; owners []int }

func newRing(nodes, vnodes int) *ring {
	type pair struct{ t uint64; o int }
	var ps []pair
	for n := 0; n < nodes; n++ {
		for i := 0; i < vnodes; i++ {
			ps = append(ps, pair{weakHash(fmt.Sprintf("node-%d#%d", n, i)), n})
		}
	}
	sort.Slice(ps, func(a, b int) bool { return ps[a].t < ps[b].t })
	r := &ring{}
	for _, p := range ps { r.toks = append(r.toks, p.t); r.owners = append(r.owners, p.o) }
	return r
}

func owner(r *ring, key string) int {
	i := sort.Search(len(r.toks), func(i int) bool { return r.toks[i] >= weakHash(key) })
	if i == len(r.toks) { i = 0 }
	return r.owners[i]
}

func main() {
	const keys = 10000
	r := newRing(3, 10)
	var load [3]int
	for i := 0; i < keys; i++ { load[owner(r, fmt.Sprintf("key-%d", i))]++ }
	fmt.Printf("弱哈希(无finalizer) 3节点×10vnode: %.0f%% / %.0f%% / %.0f%%\n",
		float64(load[0])*100/keys, float64(load[1])*100/keys, float64(load[2])*100/keys)
	fmt.Printf("原始计数: %d/%d/%d\n", load[0], load[1], load[2])
}
