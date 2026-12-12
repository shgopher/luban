// 原理版：不装数据库，用 Go 把「范式判定」走一遍。
// 输入一张表 + 一组函数依赖，输出它最高满足到第几范式。
// 核心工具是「属性闭包」：给定属性集 X，反复套用 FD，算出 X 能决定哪些属性。
package main

import (
	"fmt"
	"strings"
)

// FD 表示一条函数依赖 X -> Y。
type FD struct {
	left  []string
	right []string
}

// Table 是一张待判定的关系模式。keys 是全部候选键（可能有多个）。
type Table struct {
	name  string
	attrs []string
	keys  [][]string
	fds   []FD
}

// contains 判断 ss 里有没有 s。
func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func isSubset(a, b []string) bool {
	for _, x := range a {
		if !contains(b, x) {
			return false
		}
	}
	return true
}

// closure 用属性闭包算出 X 能决定的全部属性（Armstrong 公理的传递律）。
func closure(t Table, x []string) []string {
	result := append([]string(nil), x...)
	for changed := true; changed; {
		changed = false
		for _, fd := range t.fds {
			if isSubset(fd.left, result) {
				for _, a := range fd.right {
					if !contains(result, a) {
						result = append(result, a)
						changed = true
					}
				}
			}
		}
	}
	return result
}

// isSuperkey：X 的闭包覆盖全部属性。
func isSuperkey(t Table, x []string) bool { return len(closure(t, x)) == len(t.attrs) }

// isPrime：属性出现在任一候选键里就是主属性。
func isPrime(t Table, a string) bool {
	for _, k := range t.keys {
		if contains(k, a) {
			return true
		}
	}
	return false
}

// isProperSubsetOfSomeKey：X 是某个候选键的真子集（部分依赖的判据）。
func isProperSubsetOfSomeKey(t Table, x []string) bool {
	for _, k := range t.keys {
		if len(x) < len(k) && isSubset(x, k) {
			return true
		}
	}
	return false
}

// 2NF：非主属性不能只依赖候选键的一部分。
func check2NF(t Table) (bool, string) {
	for _, fd := range t.fds {
		if isProperSubsetOfSomeKey(t, fd.left) {
			for _, r := range fd.right {
				if !isPrime(t, r) {
					return false, fmt.Sprintf("%v -> %s：%s 是非主属性，却只依赖候选键的一部分 %v",
						fd.left, r, r, fd.left)
				}
			}
		}
	}
	return true, "非主属性都完全依赖候选键"
}

// 3NF：非主属性不能经由非键传递依赖（FD 右部含非主属性时，左部须是超键）。
func check3NF(t Table) (bool, string) {
	for _, fd := range t.fds {
		for _, r := range fd.right {
			if !isPrime(t, r) && !isSuperkey(t, fd.left) {
				return false, fmt.Sprintf("%v -> %s：非主属性 %s 经由非键 %v 传递依赖候选键",
					fd.left, r, r, fd.left)
			}
		}
	}
	return true, "不存在非主属性对候选键的传递依赖"
}

// BCNF：每个非平凡 FD 的决定因素都必须是超键（候选键的超集）。
func checkBCNF(t Table) (bool, string) {
	for _, fd := range t.fds {
		if len(fd.right) > 0 && !isSuperkey(t, fd.left) {
			return false, fmt.Sprintf("%v -> %v：决定因素 %v 的闭包是 %v，不含全部属性，不是候选键",
				fd.left, fd.right, fd.left, closure(t, fd.left))
		}
	}
	return true, "每个决定因素都是候选键"
}

func main() {
	tables := []Table{
		{
			name:  "player_game（球员-比赛）",
			attrs: []string{"player_id", "age", "game_id", "game_time", "score"},
			keys:  [][]string{{"player_id", "game_id"}},
			fds: []FD{
				{[]string{"player_id"}, []string{"age"}},
				{[]string{"game_id"}, []string{"game_time"}},
				{[]string{"player_id", "game_id"}, []string{"score"}},
			},
		},
		{
			name:  "orders_bad（订单-城市）",
			attrs: []string{"order_id", "user_id", "user_city"},
			keys:  [][]string{{"order_id"}},
			fds: []FD{
				{[]string{"order_id"}, []string{"user_id"}},
				{[]string{"user_id"}, []string{"user_city"}},
			},
		},
		{
			name:  "warehouse_keeper（仓库-管理员-物品）",
			attrs: []string{"warehouse", "keeper", "item", "qty"},
			keys:  [][]string{{"warehouse", "item"}, {"keeper", "item"}},
			fds: []FD{
				{[]string{"warehouse"}, []string{"keeper"}},
				{[]string{"keeper"}, []string{"warehouse"}},
				{[]string{"warehouse", "item"}, []string{"qty"}},
			},
		},
	}

	for _, t := range tables {
		ok2, why2 := check2NF(t)
		ok3, why3 := check3NF(t)
		okB, whyB := checkBCNF(t)
		level := "1NF"
		if ok2 {
			level = "2NF"
		}
		if ok2 && ok3 {
			level = "3NF"
		}
		if ok2 && ok3 && okB {
			level = "BCNF"
		}
		keyStrs := make([]string, len(t.keys))
		for i, k := range t.keys {
			keyStrs[i] = "(" + strings.Join(k, ",") + ")"
		}
		fmt.Printf("表：%s\n", t.name)
		fmt.Printf("  候选键：%s\n", strings.Join(keyStrs, " / "))
		fmt.Printf("  2NF=%v（%s）\n", ok2, why2)
		fmt.Printf("  3NF=%v（%s）\n", ok3, why3)
		fmt.Printf("  BCNF=%v（%s）\n", okB, whyB)
		fmt.Printf("  → 最高满足：%s\n\n", level)
	}
}
