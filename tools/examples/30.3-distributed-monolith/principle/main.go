// 30.3 原理版：只用标准库，把“发布锁步率 / 同步路径 / 共享表”算成可核对的整数。
package main

import (
	"fmt"
	"sort"
)

var releases = [][]string{
	{"order", "pricing"}, {"order", "inventory"}, {"order", "pricing", "inventory"},
	{"payment", "order"}, {"notify"}, {"order", "pricing"}, {"inventory", "order"},
	{"payment"}, {"notify", "user"}, {"order", "pricing", "inventory", "payment"},
}

var edges = [][2]string{{"order", "inventory"}, {"order", "pricing"}, {"order", "payment"}, {"payment", "user"}, {"notify", "user"}}
var writers = map[string][]string{
	"orders": {"order", "notify"}, "stock": {"inventory", "order"},
	"users": {"user", "order", "notify"}, "prices": {"pricing"},
}

func main() {
	count := map[string]int{}
	for _, r := range releases {
		for _, s := range r {
			count[s]++
		}
	}
	for _, p := range [][2]string{{"order", "pricing"}, {"order", "inventory"}, {"order", "payment"}} {
		a, b := p[0], p[1]
		both := 0
		for _, r := range releases {
			hasA, hasB := false, false
			for _, s := range r {
				if s == a {
					hasA = true
				}
				if s == b {
					hasB = true
				}
			}
			if hasA && hasB {
				both++
			}
		}
		m := count[a]
		if count[b] < m {
			m = count[b]
		}
		fmt.Printf("%-7s × %-9s 共同发布 %d / %d = %.2f\n", a, b, both, m, float64(both)/float64(m))
	}
	graph := map[string][]string{}
	for _, e := range edges {
		graph[e[0]] = append(graph[e[0]], e[1])
	}
	memo := map[string]int{}
	var depth func(string) int
	depth = func(n string) int {
		if v, ok := memo[n]; ok {
			return v
		}
		best := 0
		for _, m := range graph[n] {
			if d := depth(m); d > best {
				best = d
			}
		}
		memo[n] = best + 1
		return memo[n]
	}
	fmt.Printf("最长同步路径跳数: %d\n", depth("order"))
	var shared []string
	for t, ws := range writers {
		if len(ws) >= 2 {
			shared = append(shared, t)
		}
	}
	sort.Strings(shared)
	fmt.Printf("共享表(写者 ≥ 2): %d 张 %v\n", len(shared), shared)
}
