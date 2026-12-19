// 62.2 原理版：用 12 条事件手算「水位延迟 → 窗口完整度 vs 产出延迟」。
//
// 事件时间（Ts）与到达时间（Arr）故意错开：A14 比 A11 先到，B3 迟到，A9 更晚。
// 窗口固定为 10 秒滚动窗口；水位 W = 已见最大事件时间 - delay；
// 窗口在「窗口结束时间 <= W」时关闭，关闭后到达的事件被丢弃。
//
// 跑法：go run main.go（只需要 Go 标准库）
package main

import (
	"fmt"
	"sort"
	"strings"
)

type Ev struct {
	ID   string
	User string
	Ts   int // 事件时间（秒）
	Arr  int // 到达时间（秒）
}

// 到达顺序和事件时间不一致：A14 比 A11 先到，B3 迟到，A9 更晚。
var events = []Ev{
	{"A2", "A", 2, 2},
	{"A4", "A", 4, 4},
	{"A14", "A", 14, 15},
	{"A11", "A", 11, 16},
	{"B3", "B", 3, 17},
	{"B12", "B", 12, 18},
	{"A19", "A", 19, 19},
	{"A9", "A", 9, 24},
	{"A21", "A", 21, 22},
	{"B22", "B", 22, 23},
	{"A33", "A", 33, 34},
	{"B35", "B", 35, 36},
}

const (
	size   = 10
	maxWin = 40
)

type result struct {
	counts   map[int]int
	dropped  []string
	emitAt   map[int]int
	maxDelay int
	accepted []Ev
}

func winStart(ts int) int { return ts / size * size }

func run(delay int) result {
	order := append([]Ev(nil), events...)
	sort.Slice(order, func(i, j int) bool { return order[i].Arr < order[j].Arr })

	r := result{counts: map[int]int{}, emitAt: map[int]int{}}
	closed := map[int]bool{}
	maxTS := -1

	closeUntil := func(wm, now int) {
		for s := 0; s < maxWin; s += size {
			if !closed[s] && s+size <= wm {
				closed[s] = true
				r.emitAt[s] = now
				if d := now - (s + size); d > r.maxDelay {
					r.maxDelay = d
				}
			}
		}
	}

	for _, e := range order {
		w := winStart(e.Ts)
		if closed[w] {
			r.dropped = append(r.dropped, e.ID)
			continue
		}
		r.counts[w]++
		r.accepted = append(r.accepted, e)
		if e.Ts > maxTS {
			maxTS = e.Ts
		}
		closeUntil(maxTS-delay, e.Arr)
	}
	// 流结束：把所有窗口按最终水位刷出
	for s := 0; s < maxWin; s += size {
		if !closed[s] {
			closed[s] = true
			r.emitAt[s] = order[len(order)-1].Arr
			if d := r.emitAt[s] - (s + size); d > r.maxDelay {
				r.maxDelay = d
			}
		}
	}
	return r
}

// byEventTime 返回按事件时间排好序的全部事件。
// 演示滑动 / 会话窗口的「形状」时用它，避免某条事件被迟到丢弃后干扰形状对比。
func byEventTime() []Ev {
	all := append([]Ev(nil), events...)
	sort.Slice(all, func(i, j int) bool { return all[i].Ts < all[j].Ts })
	return all
}

func main() {
	fmt.Println("=== 水位延迟对「完整度 vs 延迟」的影响（10s 滚动窗口）===")
	fmt.Printf("%-8s %-18s %-10s %-12s\n", "delay", "counts(0,10,20,30)", "dropped", "max-emit-delay")
	for _, d := range []int{0, 5, 20} {
		r := run(d)
		var cs []string
		for s := 0; s < maxWin; s += size {
			cs = append(cs, fmt.Sprint(r.counts[s]))
		}
		fmt.Printf("%-8d %-18s %-10d %ds\n", d, strings.Join(cs, ","), len(r.dropped), r.maxDelay)
	}

	r5 := run(5)
	fmt.Println("\n=== delay=5s 的窗口产出明细 ===")
	fmt.Printf("%-10s %-6s %-8s %-5s %s\n", "window", "count", "emit-at", "end", "events")
	for s := 0; s < maxWin; s += size {
		var ids []string
		for _, e := range r5.accepted {
			if winStart(e.Ts) == s {
				ids = append(ids, e.ID)
			}
		}
		fmt.Printf("%-10s %-6d %-8d %-5d %s\n", fmt.Sprintf("[%02d,%02d)", s, s+size), r5.counts[s], r5.emitAt[s], s+size, strings.Join(ids, ","))
	}
	fmt.Printf("迟到丢弃：%v\n", r5.dropped)

	fmt.Println("\n=== 滑动窗口（size=10s, slide=5s，按事件时间，全部 12 条）===")
	fmt.Printf("%-14s %s\n", "window", "count")
	for s := 0; s < maxWin; s += 5 {
		c := 0
		for _, e := range events {
			if e.Ts >= s && e.Ts < s+size {
				c++
			}
		}
		fmt.Printf("[%02d,%02d)      %d\n", s, s+size, c)
	}

	fmt.Println("\n=== 会话窗口（gap=5s，按用户，按事件时间，全部 12 条）===")
	for _, user := range []string{"A", "B"} {
		var ts []int
		for _, e := range byEventTime() {
			if e.User == user {
				ts = append(ts, e.Ts)
			}
		}
		sessions := [][2]int{}
		for _, t := range ts {
			if len(sessions) == 0 || t-sessions[len(sessions)-1][1] > 5 {
				sessions = append(sessions, [2]int{t, t})
			} else {
				sessions[len(sessions)-1][1] = t
			}
		}
		fmt.Printf("user %s: %d 个会话 %v\n", user, len(sessions), sessions)
	}

	fmt.Println("\n结论：水位延迟 0 时 [0,10) 只有 2 条（B3 与 A9 被丢）；延迟 5s 补回 B3，但 A9 仍丢；")
	fmt.Println("      延迟 20s 全部收齐，代价是 [0,10) 的结果要等到 34s 才最终确定。")
}