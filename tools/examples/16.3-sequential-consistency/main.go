// 16.3 顺序一致性判定器：枚举尊重程序顺序的排列，检查读值是否可由单副本语义解释；
// 线性一致再额外要求排列尊重实时顺序。输入固定，不取时间、不联网、不用随机数。
package main

import "fmt"

type op struct {
	proc    int    // 进程号
	kind    byte   // 'W' 写 / 'R' 读
	key     string // 对象名
	val     int    // 写的值或读观察到的值
	start   int    // 调用时刻
	end     int    // 返回时刻
}

func label(o op) string {
	if o.kind == 'W' {
		return fmt.Sprintf("P%d:W(%s,%d)", o.proc, o.key, o.val)
	}
	return fmt.Sprintf("P%d:R(%s)=%d", o.proc, o.key, o.val)
}

// generate 枚举所有尊重程序顺序的排列。h 中同一进程的操作必须按程序顺序排列。
func generate(h []op, used []bool, cur []int, out *[][]int) {
	if len(cur) == len(h) {
		p := append([]int(nil), cur...)
		*out = append(*out, p)
		return
	}
	for i := range h {
		if used[i] {
			continue
		}
		ready := true
		for j := 0; j < i; j++ {
			if h[j].proc == h[i].proc && !used[j] {
				ready = false
				break
			}
		}
		if !ready {
			continue
		}
		used[i] = true
		generate(h, used, append(cur, i), out)
		used[i] = false
	}
}

// valueOK 用单副本语义重放：写覆盖值，读必须读到当前值。
func valueOK(h []op, perm []int) bool {
	state := map[string]int{}
	for _, i := range perm {
		o := h[i]
		if o.kind == 'W' {
			state[o.key] = o.val
		} else if state[o.key] != o.val {
			return false
		}
	}
	return true
}

// realTimeOK 要求不重叠的操作按物理先后排列：若 B 在 A 开始前就已返回，B 必须在 A 前。
func realTimeOK(h []op, perm []int) bool {
	pos := make(map[int]int, len(perm))
	for i, idx := range perm {
		pos[idx] = i
	}
	for i, a := range perm {
		for _, b := range perm[i+1:] {
			if h[b].end < h[a].start {
				return false
			}
		}
	}
	return true
}

type result struct {
	total, sc, lin int
	witness        []int
}

func check(h []op) result {
	var perms [][]int
	generate(h, make([]bool, len(h)), nil, &perms)
	r := result{total: len(perms)}
	for _, p := range perms {
		if !valueOK(h, p) {
			continue
		}
		r.sc++
		if r.witness == nil {
			r.witness = append([]int(nil), p...)
		}
		if realTimeOK(h, p) {
			r.lin++
		}
	}
	return r
}

func show(name string, h []op) {
	r := check(h)
	fmt.Printf("%s | 排列=%d | SC=%d | LIN=%d\n", name, r.total, r.sc, r.lin)
	if r.witness != nil {
		fmt.Print("  SC 合法顺序：")
		for i, idx := range r.witness {
			if i > 0 {
				fmt.Print(" → ")
			}
			fmt.Print(label(h[idx]))
		}
		fmt.Println()
	}
}

func main() {
	show("H1 写完返回后读新值", []op{
		{1, 'W', "x", 1, 0, 1}, {2, 'R', "x", 1, 2, 3},
	})
	show("H2 写完返回后读旧值", []op{
		{1, 'W', "x", 1, 0, 1}, {2, 'R', "x", 0, 2, 3},
	})
	show("H3 同进程读 1 又读 0", []op{
		{1, 'W', "x", 1, 0, 1}, {1, 'R', "x", 0, 2, 3},
	})
	show("H4 两进程各读自己的写", []op{
		{1, 'W', "x", 1, 0, 2}, {1, 'R', "x", 1, 3, 4},
		{2, 'W', "x", 2, 0, 2}, {2, 'R', "x", 2, 3, 4},
	})
	show("H5 两进程看到相反写序", []op{
		{1, 'W', "x", 1, 0, 1}, {1, 'R', "x", 2, 2, 3},
		{2, 'W', "x", 2, 0, 1}, {2, 'R', "x", 1, 2, 3},
	})
	show("H6 两个写完成后读初值", []op{
		{1, 'W', "x", 1, 0, 1}, {2, 'W', "x", 2, 2, 3}, {3, 'R', "x", 0, 4, 5},
	})

	xy := []op{
		{1, 'W', "X", 1, 0, 1}, {1, 'W', "Y", 1, 2, 3},
		{2, 'R', "Y", 1, 4, 5}, {2, 'R', "X", 0, 6, 7},
	}
	show("反例·只看 X", []op{xy[0], xy[3]})
	show("反例·只看 Y", []op{xy[1], xy[2]})
	show("反例·X+Y 合并", xy)
}
