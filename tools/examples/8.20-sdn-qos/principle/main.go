package main

// 8.20 原理版：把 SDN 的两件事缩成可跑的最小模型。
// 第一件：流表匹配——按优先级从高到低找第一条匹配，都不匹配就默认 drop。
// 第二件：HTB 借流量——先保各分支 rate，空闲带宽再借给饥饿分支，封顶 ceil。
// 这是教学简化模型，真实 HTB 按 quantum 加权轮转借带宽，这里按 rate 从大到小逐个借，便于手算；结论方向一致。

import (
	"fmt"
	"strings"
)

type flow struct {
	prio     int
	ipPrefix string // 目的 IP 前缀，如 "10.0.0." 表示 /24
	dport    string // 目的端口，空串表示任意端口
	action   string
}

// matchPacket 返回这条包命中的动作；先高优先级，都不匹配 drop。
// pkt 形如 "10.0.0.5:80"，冒号前是 IP、冒号后是端口。
func matchPacket(pkt string, flows []flow) string {
	parts := strings.SplitN(pkt, ":", 2)
	ip, port := parts[0], ""
	if len(parts) == 2 {
		port = parts[1]
	}
	for _, f := range flows { // flows 已按 prio 从高到低排好
		if !strings.HasPrefix(ip, f.ipPrefix) {
			continue
		}
		if f.dport != "" && f.dport != port {
			continue
		}
		return f.action
	}
	return "drop"
}

type class struct {
	name               string
	rate, ceil, demand int // 单位 kbps，都按 1 秒算
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// allocate 先给每个分支保证速率，再把剩余带宽借给饥饿分支，封顶 ceil。
func allocate(root int, cs []class) []int {
	got := make([]int, len(cs))
	used := 0
	for i, c := range cs {
		got[i] = minInt(c.demand, c.rate)
		used += got[i]
	}
	// 承诺超卖：保证速率之和超过根节点，按比例缩水，忙时集体掉速。
	if used > root {
		scale := float64(root) / float64(used)
		sum := 0
		for i := range got {
			got[i] = int(float64(got[i]) * scale)
			sum += got[i]
		}
		got[0] += root - sum // 余数给第一个分支，保证总和精确
		return got
	}
	pool := root - used
	// 按 rate 从大到小，把空闲带宽借给还有未满足需求的分支。
	for {
		best := -1
		for i, c := range cs {
			hungry := c.demand > got[i] && got[i] < c.ceil
			if hungry && (best < 0 || c.rate > cs[best].rate) {
				best = i
			}
		}
		if best < 0 || pool <= 0 {
			break
		}
		give := minInt(pool, minInt(cs[best].demand-got[best], cs[best].ceil-got[best]))
		got[best] += give
		pool -= give
	}
	return got
}

func show(label string, root int, cs []class) {
	got := allocate(root, cs)
	fmt.Printf("%-16s root=%3d → ", label, root)
	for i, c := range cs {
		fmt.Printf("%s=%3d ", c.name, got[i])
	}
	fmt.Println()
}

func main() {
	// 第一件：流表。两条规则，第二条覆盖更广但优先级低。
	flows := []flow{
		{10, "10.0.0.", "80", "enqueue:1:10"}, // 目的网段 10.0.0.0/24 且端口 80
		{5, "10.0.0.", "", "enqueue:1:11"},    // 同网段其余端口
	}
	for _, p := range []string{"10.0.0.5:80", "10.0.0.9:443", "8.8.8.8:53"} {
		fmt.Printf("pkt=%-20s action=%s\n", p, matchPacket(p, flows))
	}
	fmt.Println()

	// 第二件：HTB。根 100kbps，三个分支 rate 30/10/60，ceil 都 100。
	cs := []class{
		{"A", 30, 100, 100},
		{"B", 10, 100, 100},
		{"C", 60, 100, 100},
	}
	show("三流都满", 100, cs) // A=30 B=10 C=60
	cs[1].demand = 0
	show("B 空闲", 100, cs) // B 的 10 借给 rate 最大的 C → A=30 B=0 C=70
	cs[0].demand = 0
	show("A、B 空闲", 100, cs) // A、B 的 40 都借给 C，但 ceil=100 封顶 → C=100
	for i := range cs {
		cs[i].demand = 100
	}
	show("root80超卖", 80, cs) // rate 之和 100>80，按比例缩水 → A=24 B=8 C=48
}
