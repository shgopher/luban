package main

import (
	"fmt"
	"math/rand"
	"sort"
)

// push 型 gossip：每轮每个已感染节点向 fanout 个随机节点推消息。
func trial(n, fanout int, rnd *rand.Rand) (rounds, msgs int) {
	infected := make([]bool, n)
	infected[0] = true
	count := 1
	for count < n {
		rounds++
		var newly []int
		for i := 0; i < n; i++ {
			if !infected[i] {
				continue
			}
			for k := 0; k < fanout; k++ {
				t := rnd.Intn(n)
				msgs++
				if !infected[t] {
					newly = append(newly, t)
				}
			}
		}
		for _, t := range newly {
			if !infected[t] {
				infected[t] = true
				count++
			}
		}
	}
	return rounds, msgs
}

func main() {
	rnd := rand.New(rand.NewSource(5))
	for _, n := range []int{100, 1000, 10000} {
		var rs, ms []int
		for i := 0; i < 500; i++ {
			r, m := trial(n, 3, rnd)
			rs = append(rs, r)
			ms = append(ms, m)
		}
		sort.Ints(rs)
		sort.Ints(ms)
		fmt.Printf("N=%-6d fanout=3  轮数 中位=%2d p95=%2d  消息 中位=%6d  每节点均摊=%.1f\n",
			n, rs[len(rs)/2], rs[int(0.95*float64(len(rs)))],
			ms[len(ms)/2], float64(ms[len(ms)/2])/float64(n))
	}
}
