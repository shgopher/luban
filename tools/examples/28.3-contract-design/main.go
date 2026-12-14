// 原理版：只做结构比较，演示「删字段 / 改类型 / 加可选」三件事。
// 完整实现与生产门禁见 README.md。
package main

import "fmt"

type field struct{ name, typ string; req bool }

func check(old, next []field) ([]string, bool) {
	var out []string
	bad := false
	index := func(fs []field) map[string]field {
		m := make(map[string]field, len(fs))
		for _, f := range fs {
			m[f.name] = f
		}
		return m
	}
	o, n := index(old), index(next)
	report := func(name, change, verdict string, broken bool) {
		out = append(out, fmt.Sprintf("%-8s %-8s → %s", name, change, verdict))
		bad = bad || broken
	}
	for _, f := range old { // 老字段：删了、改类型、从可选变必填，都是破坏
		g, ok := n[f.name]
		switch {
		case !ok:
			report(f.name, "删除字段", "破坏", true)
		case g.typ != f.typ:
			report(f.name, "改类型", "破坏", true)
		case g.req && !f.req:
			report(f.name, "改为必填", "破坏", true)
		}
	}
	for _, f := range next { // 新字段：加可选兼容，加必填破坏
		if _, ok := o[f.name]; !ok {
			verdict, broken := "兼容", false
			if f.req {
				verdict, broken = "破坏", true
			}
			report(f.name, "新增字段", verdict, broken)
		}
	}
	return out, bad
}

func main() {
	old := []field{{"amount", "int", true}, {"status", "string", true}}
	next := []field{{"amount", "string", true}, {"note", "string", false}}
	lines, breaking := check(old, next)
	for _, line := range lines {
		fmt.Println(line)
	}
	fmt.Printf("结论：存在破坏性变更 = %v\n", breaking)
	fmt.Println("注：单位/含义变化不改类型，结构比较查不出，需人工评审。")
}
