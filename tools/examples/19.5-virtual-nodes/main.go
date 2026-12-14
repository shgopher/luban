package main

import (
	"fmt"
	"math"
	"sort"
)

func hash(s string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

type ring struct {
	toks   []uint64
	owners []int
}

func newRing(nodes, vnodes int, salt string) *ring {
	type pair struct {
		t uint64
		o int
	}
	var ps []pair
	for n := 0; n < nodes; n++ {
		for i := 0; i < vnodes; i++ {
			ps = append(ps, pair{hash(fmt.Sprintf("%s-%d#%d", salt, n, i)), n})
		}
	}
	sort.Slice(ps, func(a, b int) bool { return ps[a].t < ps[b].t })
	r := &ring{}
	for _, p := range ps {
		r.toks = append(r.toks, p.t)
		r.owners = append(r.owners, p.o)
	}
	return r
}

func (r *ring) owner(key string) int {
	i := sort.Search(len(r.toks), func(i int) bool { return r.toks[i] >= hash(key) })
	if i == len(r.toks) {
		i = 0
	}
	return r.owners[i]
}

func evaluate(before, after *ring, nodes, keys int) (maxRatio, cv, moved float64) {
	load := make([]float64, nodes)
	m := 0
	for i := 0; i < keys; i++ {
		k := fmt.Sprintf("key-%d", i)
		o := before.owner(k)
		load[o]++
		if o != after.owner(k) {
			m++
		}
	}
	mean := float64(keys) / float64(nodes)
	variance := 0.0
	for _, v := range load {
		if v > maxRatio {
			maxRatio = v
		}
		variance += (v - mean) * (v - mean)
	}
	return maxRatio / mean, math.Sqrt(variance/float64(nodes)) / mean, float64(m) * 100 / float64(keys)
}

func main() {
	const keys = 100000
	const trials = 30
	fmt.Printf("%-9s %-12s %-12s %-14s\n", "每节点token", "最大/平均", "变异系数", "扩容 3→4 迁移")
	for _, v := range []int{1, 10, 100, 1000} {
		var sumMax, sumCV, sumMoved float64
		for t := 0; t < trials; t++ {
			salt := fmt.Sprintf("t%d", t)
			b := newRing(3, v, salt)
			a := newRing(4, v, salt)
			mx, cv, mv := evaluate(b, a, 3, keys)
			sumMax += mx
			sumCV += cv
			sumMoved += mv
		}
		fmt.Printf("%-9d %-12.2f %-12.2f %-8s\n", v, sumMax/trials, sumCV/trials,
			fmt.Sprintf("%.1f%%", sumMoved/trials))
	}
}
