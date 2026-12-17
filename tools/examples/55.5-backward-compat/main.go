// 55.5 向后兼容 · 原理版兼容性分类器
// 用法：GO111MODULE=off go run main.go
// 退出码：0 = 全部兼容；1 = 至少一个 schema 有 BREAKING。
package main

import (
	"fmt"
	"os"
	"sort"
)

type field struct {
	name     string
	typ      string
	required bool
	enum     []string
	def      string // 默认值；"" 表示没有默认值
	semantic string // 单位/时区这类语义；工具默认查不出，写进契约才能比较
}

type schema struct {
	name   string
	fields []field
}

type finding struct {
	level, item, detail string
}

func has(fs []field, name string) (field, bool) {
	for _, f := range fs {
		if f.name == name {
			return f, true
		}
	}
	return field{}, false
}

func in(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// compare 判「旧消费者读新数据、旧写入方写新数据」这一侧：
// 旧契约里的每个字段，新契约必须还能让旧代码正确工作。
func compare(old, new schema) []finding {
	var fs []finding
	add := func(level, item, detail string) {
		fs = append(fs, finding{level, item, detail})
	}

	for _, o := range old.fields {
		n, ok := has(new.fields, o.name)
		if !ok {
			add("BREAKING", o.name, "字段被删除；旧消费者仍在读它")
			continue
		}
		if n.typ != o.typ {
			add("BREAKING", o.name, fmt.Sprintf("类型 %s → %s；旧解析器会失败或截断", o.typ, n.typ))
		}
		if n.semantic != o.semantic {
			add("BREAKING", o.name, fmt.Sprintf("语义 %s → %s；类型没变，值的意思变了", o.semantic, n.semantic))
		}
		for _, v := range o.enum {
			if !in(n.enum, v) {
				add("BREAKING", o.name, fmt.Sprintf("枚举值 %q 被删除；旧数据/旧调用方仍可能传它", v))
			}
		}
		var added []string
		for _, v := range n.enum {
			if !in(o.enum, v) {
				added = append(added, v)
			}
		}
		if len(added) > 0 {
			sort.Strings(added)
			add("WARN", o.name, fmt.Sprintf("枚举新增 %s；旧消费者的 switch 必须能走 default", join(added)))
		}
		if o.required && !n.required {
			add("WARN", o.name, "由必填改为可选；旧写入方可能仍按必填校验")
		}
		if !o.required && n.required {
			add("BREAKING", o.name, "由可选改为必填；旧调用方不传会失败")
		}
		if o.def != n.def {
			add("WARN", o.name, fmt.Sprintf("默认值 %q → %q；行为可能变", o.def, n.def))
		}
	}

	for _, n := range new.fields {
		if _, ok := has(old.fields, n.name); ok {
			continue
		}
		switch {
		case n.required && n.def == "":
			add("BREAKING", n.name, "新增必填字段且无默认值；旧写入方无法构造合法数据")
		case n.required:
			add("WARN", n.name, fmt.Sprintf("新增必填字段但带默认值 %q；旧写入方不传时按默认值走，需评审", n.def))
		default:
			add("OK", n.name, "新增可选字段；旧消费者忽略即可")
		}
	}
	return fs
}

func join(xs []string) string {
	s := ""
	for i, x := range xs {
		if i > 0 {
			s += "、"
		}
		s += x
	}
	return s
}

func report(title string, old, new schema) bool {
	fs := compare(old, new)
	fmt.Println(title)
	fmt.Printf("%-9s %-14s %s\n", "LEVEL", "FIELD", "DETAIL")
	count := map[string]int{}
	for _, f := range fs {
		count[f.level]++
	}
	for _, l := range []string{"BREAKING", "WARN", "OK"} {
		for _, f := range fs {
			if f.level == l {
				fmt.Printf("%-9s %-14s %s\n", l, f.item, f.detail)
			}
		}
	}
	ok := count["BREAKING"] == 0
	verdict := "COMPATIBLE"
	if !ok {
		verdict = "INCOMPATIBLE"
	}
	fmt.Printf("结论：%s（BREAKING %d，WARN %d，OK %d）\n\n",
		verdict, count["BREAKING"], count["WARN"], count["OK"])
	return ok
}

func main() {
	// ① 事件 schema：删字段 + 改类型 + 加枚举 + 加必填带默认值
	v1 := schema{"OrderEvent v1", []field{
		{"id", "string", true, nil, "", ""},
		{"amount", "int32", true, nil, "", "yuan"},
		{"status", "string", true, []string{"created", "paid"}, "", ""},
		{"note", "string", false, nil, "", ""},
		{"currency", "string", true, nil, "", ""},
	}}
	v2 := schema{"OrderEvent v2", []field{
		{"id", "string", true, nil, "", ""},
		{"amount", "int64", true, nil, "", "yuan"}, // 改类型
		{"status", "string", true, []string{"created", "paid", "refunded"}, "", ""}, // 加枚举值
		{"currency", "string", true, nil, "", ""},
		{"coupon", "string", false, nil, "", ""},     // 新增可选
		{"channel", "string", true, nil, "web", ""}, // 新增必填但带默认值
		// note 被删除
	}}
	ok1 := report("① 事件 schema：v1 → v2（删字段 + 改类型 + 加枚举 + 加必填）", v1, v2)

	// ② HTTP 响应：只新增可选字段
	resp20 := schema{"HTTP Resp 2.0", []field{
		{"code", "int", true, nil, "", ""},
		{"message", "string", true, nil, "", ""},
		{"data", "object", false, nil, "", ""},
	}}
	resp21 := schema{"HTTP Resp 2.1", []field{
		{"code", "int", true, nil, "", ""},
		{"message", "string", true, nil, "", ""},
		{"data", "object", false, nil, "", ""},
		{"request_id", "string", false, nil, "", ""},
	}}
	ok2 := report("② HTTP 响应：2.0 → 2.1（只新增可选字段）", resp20, resp21)

	// ③ HTTP 请求：收紧必填 + 改默认值 + 改语义（类型都没变）
	req10 := schema{"HTTP Req 1.0", []field{
		{"id", "string", true, nil, "", ""},
		{"note", "string", false, nil, "", ""},
		{"currency", "string", true, nil, "", "yuan"},
		{"status", "string", true, []string{"created", "paid"}, "created", ""},
	}}
	req11 := schema{"HTTP Req 1.1", []field{
		{"id", "string", true, nil, "", ""},
		{"note", "string", true, nil, "", ""},
		{"currency", "string", true, nil, "", "cents"},
		{"status", "string", true, []string{"created", "paid"}, "paid", ""},
	}}
	ok3 := report("③ HTTP 请求：1.0 → 1.1（收紧必填 + 改默认值 + 改语义）", req10, req11)

	fmt.Printf("三次发布都通过？%v\n", ok1 && ok2 && ok3)
	if !ok1 || !ok2 || !ok3 {
		os.Exit(1)
	}
}