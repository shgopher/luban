// 15.4 原理版：三色标记的两条写屏障规则 + GOGC 目标堆的整数账。
// 无第三方依赖，go run main.go 即可复跑；输出固定，不含时间戳。
package main

import "fmt"

// color: w=白（未访问），g=灰（待扫描），b=黑（已扫描完）。
func mark(barrier bool) {
	edges := [][]int{{2, 3}, {}, {4}, {}, {}} // 对象 1..5 的引用；切片下标 0 代表对象 1
	color := []byte{'w', 'w', 'w', 'w', 'w'}
	color[0] = 'g'
	fmt.Printf("start   gray=[1]  white=[2 3 4 5]\n")

	for id := 1; id <= 5; id++ {
		if color[id-1] != 'g' {
			continue
		}
		for _, next := range edges[id-1] {
			if color[next-1] == 'w' {
				color[next-1] = 'g'
			}
		}
		color[id-1] = 'b'
		fmt.Printf("scan %d  gray->black,  newly gray=%v\n", id, grays(color))
		if id == 2 {
			// 用户代码此刻改写：黑 2 新增指向白 5；灰 3 对白 4 的旧引用被删除。
			edges[1] = []int{5}
			edges[2] = nil
			fmt.Printf("mutate  black 2 gains 2->5; gray 3 loses 3->4 (both 4 and 5 are white)\n")
			if barrier {
				if color[4] == 'w' {
					color[4] = 'g' // 插入屏障：新指向的白对象标灰
					fmt.Printf("barrier insert: shade 5, gray=%v\n", grays(color))
				}
				if color[3] == 'w' {
					color[3] = 'g' // 删除屏障：被覆盖的旧对象标灰
					fmt.Printf("barrier delete: shade 4, gray=%v\n", grays(color))
				}
			}
		}
	}
	if barrier {
		color[4] = 'b'
	}
	live := []int{}
	for i, c := range color {
		if c != 'w' {
			live = append(live, i+1)
		}
	}
	fmt.Printf("result  barrier=%-5t live=%v swept=%v\n\n", barrier, live, whites(color))
}

func grays(c []byte) []int {
	var out []int
	for i, x := range c {
		if x == 'g' {
			out = append(out, i+1)
		}
	}
	return out
}

func whites(c []byte) []int {
	var out []int
	for i, x := range c {
		if x == 'w' {
			out = append(out, i+1)
		}
	}
	return out
}

func goal(liveMiB, rootsMiB, percent int) int {
	return liveMiB + (liveMiB+rootsMiB)*percent/100
}

func main() {
	fmt.Println("== 三色标记：同一段用户改写，两种屏障 ==")
	mark(false)
	mark(true)

	fmt.Println("== GOGC 目标堆（Go 1.18+：根也计入）==")
	fmt.Println("live=8MiB roots=2MiB -> goal=live+(live+roots)*GOGC/100")
	for _, p := range []int{50, 100, 200} {
		fmt.Printf("GOGC=%-3d goal=%dMiB\n", p, goal(8, 2, p))
	}
	fmt.Printf("GOGC=200 + 软上限 20MiB -> 实际目标不超过 %dMiB\n", min(goal(8, 2, 200), 20))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
