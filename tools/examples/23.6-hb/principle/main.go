package main

import "fmt"

// event 是一个事件：id 是名字，edges 存它的直接前驱（程序顺序边 + 消息边）。
// 这里故意不用任何时钟，只用图上的边求传递闭包，对应 happened-before 的三条规则。
type event struct {
	id      string
	edges   []string // 直接前驱：规则 1（程序顺序）和规则 2（消息传递）连出的边
	lamport int      // 只为后面演示 Lamport 时钟的局限，不参与可达性判定
}

func main() {
	// 三个进程，共 8 个事件。P1: e1,e2,e3  P2: f1,f2,f3  P3: g1,g2
	evs := []*event{
		{id: "e1"}, {id: "e2"}, {id: "e3"},
		{id: "f1"}, {id: "f2"}, {id: "f3"},
		{id: "g1"}, {id: "g2"},
	}
	byID := map[string]*event{}
	for _, e := range evs {
		byID[e.id] = e
	}
	link := func(a, b string) { byID[b].edges = append(byID[b].edges, a) }

	// 规则 1：同一进程内，程序顺序连边
	link("e1", "e2")
	link("e2", "e3")
	link("f1", "f2")
	link("f2", "f3")
	link("g1", "g2")
	// 规则 2：消息发送 → 接收（e2 发消息给 f2，f3 发消息给 g2）
	link("e2", "f2")
	link("f3", "g2")

	// 规则 3：传递闭包。对每个事件做一次 DFS，看它能沿边走到谁。
	// reach[a][b] = true 表示 a → b（a 因果先于 b）。
	reach := map[string]map[string]bool{}
	for _, e := range evs {
		seen := map[string]bool{}
		stack := []string{e.id}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, nxt := range evs {
				if seen[nxt.id] {
					continue
				}
				for _, pre := range nxt.edges {
					if pre == cur { // cur 是 nxt 的直接前驱，所以 cur → nxt
						seen[nxt.id] = true
						stack = append(stack, nxt.id)
						break
					}
				}
			}
		}
		reach[e.id] = seen
	}

	// 顺手按拓扑序算一遍 Lamport 时钟：C(e) = max(所有直接前驱的 C) + 1
	order := []string{"e1", "f1", "g1", "e2", "f2", "e3", "f3", "g2"}
	for _, id := range order {
		m := 0
		for _, pre := range byID[id].edges {
			if byID[pre].lamport > m {
				m = byID[pre].lamport
			}
		}
		byID[id].lamport = m + 1
	}

	fmt.Println("=== 由定义（可达性）算出的 happened-before 关系 ===")
	fmt.Printf("%4s", "")
	for _, e := range evs {
		fmt.Printf("%4s", e.id)
	}
	fmt.Println()
	for _, a := range evs {
		fmt.Printf("%4s", a.id)
		for _, b := range evs {
			switch {
			case a.id == b.id:
				fmt.Printf("%4s", "=")
			case reach[a.id][b.id]:
				fmt.Printf("%4s", "→")
			case reach[b.id][a.id]:
				fmt.Printf("%4s", "←")
			default:
				fmt.Printf("%4s", "∥")
			}
		}
		fmt.Println()
	}

	// 并发对：无序的事件对里，两个方向都不可达
	conc := 0
	for i := 0; i < len(evs); i++ {
		for j := i + 1; j < len(evs); j++ {
			a, b := evs[i].id, evs[j].id
			if !reach[a][b] && !reach[b][a] {
				conc++
			}
		}
	}
	total := len(evs) * (len(evs) - 1) / 2
	fmt.Printf("\n并发对：%d / %d（%.0f%%）\n", conc, total, 100*float64(conc)/float64(total))

	// Lamport 时钟只给必要条件：C(a) < C(b) 不能推出 a → b
	fmt.Println("\n=== Lamport 时钟的局限（C(a) < C(b) 不代表 a → b）===")
	fmt.Printf("%-4s %-4s %-6s %-6s %-8s\n", "a", "b", "C(a)", "C(b)", "真实关系")
	for _, pair := range [][2]string{{"f1", "e3"}, {"e3", "f2"}, {"e1", "f3"}} {
		a, b := byID[pair[0]], byID[pair[1]]
		rel := "并发 ∥"
		if reach[a.id][b.id] {
			rel = "a → b"
		} else if reach[b.id][a.id] {
			rel = "b → a"
		}
		fmt.Printf("%-4s %-4s %-6d %-6d %-8s\n", a.id, b.id, a.lamport, b.lamport, rel)
	}
}
