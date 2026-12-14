package main

import (
	"fmt"
	"strings"
)

// 谱系图里的每一层，就是这组开关少一个 true
type guarantee struct {
	realTime, totalOrder, causalOrder, txAtomic bool
}

type op struct {
	name string // 操作名，同时是读到的值
	proc string // 发起客户端
	inv  int    // 调用时刻
	res  int    // 返回时刻
	kind string // "w" 写 / "r" 读
	val  int    // 写值或读到的值
}

// perm 是 3 个操作的全排列；pos[opIndex] = 该操作在候选全序里的位置
func check(ops []op, pos [3]int, respectRealTime bool) (bool, string) {
	for i := range ops {
		for j := range ops {
			// 同一客户端的程序序：P1 的 W 必须排在 R1 前面
			if ops[i].proc == ops[j].proc && ops[i].inv < ops[j].inv && pos[i] > pos[j] {
				return false, ""
			}
			// 实时序：i 的响应早于 j 的调用，i 必须排在 j 前面
			if respectRealTime && ops[i].res < ops[j].inv && pos[i] > pos[j] {
				return false, ""
			}
		}
	}
	cur, order := 0, make([]string, 3) // 初始值为 0
	for idx, p := range pos {
		o := ops[p]
		if o.kind == "w" {
			cur = o.val
		} else if cur != o.val {
			return false, "" // 读到的值不等于全序里最后一次写
		}
		order[idx] = o.name
	}
	return true, strings.Join(order, " → ")
}

func main() {
	g := guarantee{realTime: true, totalOrder: true, causalOrder: true, txAtomic: false}
	fmt.Printf("线性一致这一层：实时序=%v 全序=%v 因果序=%v 事务原子=%v\n", g.realTime, g.totalOrder, g.causalOrder, g.txAtomic)

	ops := []op{
		{"W(x=1)", "P1", 1, 2, "w", 1},
		{"R2(x)=0", "P2", 3, 4, "r", 0},
		{"R1(x)=1", "P1", 5, 6, "r", 1},
	}
	perms := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, label := range []string{"顺序一致", "线性一致"} {
		ok, seq := false, ""
		for _, p := range perms {
			if good, s := check(ops, p, label == "线性一致"); good {
				ok, seq = true, s
				break
			}
		}
		if ok {
			fmt.Printf("%s：通过，候选全序 %s\n", label, seq)
		} else {
			fmt.Printf("%s：打回，没有同时满足实时序与读值的全序（R2 应读到 1，实际读到 0）\n", label)
		}
	}
}
