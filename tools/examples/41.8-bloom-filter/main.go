package main

import (
	"fmt"
	"hash/fnv"
	"math"
)

type bloom struct {
	bits []uint64
	m    uint64
	k    uint64
}

func New(n int, p float64) *bloom {
	m := uint64(math.Ceil(-float64(n) * math.Log(p) / (math.Ln2 * math.Ln2)))
	k := uint64(math.Round(float64(m) / float64(n) * math.Ln2))
	if k < 1 {
		k = 1
	}
	return &bloom{bits: make([]uint64, (m+63)/64), m: m, k: k}
}

func hash64(s string) (uint64, uint64) {
	h := fnv.New64a()
	h.Write([]byte(s))
	h1 := h.Sum64()
	h2 := (h1 >> 33) | (h1 << 31)
	h2 *= 0x9e3779b97f4a7c15
	h2 ^= h2 >> 29
	if h2 == 0 {
		h2 = 1
	}
	return h1, h2
}

func (b *bloom) Add(s string) {
	h1, h2 := hash64(s)
	for i := uint64(0); i < b.k; i++ {
		pos := (h1 + i*h2) % b.m
		b.bits[pos/64] |= 1 << (pos % 64)
	}
}

func (b *bloom) MayContain(s string) bool {
	h1, h2 := hash64(s)
	for i := uint64(0); i < b.k; i++ {
		pos := (h1 + i*h2) % b.m
		if b.bits[pos/64]&(1<<(pos%64)) == 0 {
			return false
		}
	}
	return true
}

func measureFP(b *bloom, n int) float64 {
	fp := 0
	for i := 0; i < n; i++ {
		if b.MayContain(fmt.Sprintf("absent:%d", i)) {
			fp++
		}
	}
	return float64(fp) / float64(n)
}

func main() {
	const n = 100_000

	b := New(n, 0.01)
	for i := 0; i < n; i++ {
		b.Add(fmt.Sprintf("user:%d", i))
	}
	fmt.Printf("① 设计 p=1%%，n=%d：m=%d bit（%.1f bit/key），k=%d，实测误判率 %.2f%%\n",
		n, b.m, float64(b.m)/float64(n), b.k, 100*measureFP(b, n))

	b2 := New(n, 0.01)
	for i := 0; i < 2*n; i++ {
		b2.Add(fmt.Sprintf("user:%d", i))
	}
	fmt.Printf("② 超容量 2 倍（装入 %d 个）：实测误判率 %.1f%%\n", 2*n, 100*measureFP(b2, n))

	const absentKeys, repeats = 1000, 100
	dbLoads := 0
	for i := 0; i < absentKeys; i++ {
		k := fmt.Sprintf("absent:%d", i)
		for j := 0; j < repeats; j++ {
			if b.MayContain(k) {
				dbLoads++
			}
		}
	}
	fmt.Printf("③ 10 万次「查不存在」：挡掉 %d 次，放行回源 %d 次\n",
		absentKeys*repeats-dbLoads, dbLoads)
}
