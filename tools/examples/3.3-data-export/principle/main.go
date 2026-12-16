// 原理版：把法规门槛折成一张可手算的判定表，纯标准库，不依赖任何服务。
// 门槛取自《促进和规范数据跨境流动规定》第 5/7/8 条与《个人信息出境认证办法》第 5 条。
package main

import "fmt"

type flow struct {
	id                  string
	ciio, important     bool
	pi, sensitive       int
}

// route 返回「该走哪条路」和「依据哪一条」，顺序不能反：先看身份/类别，再数人数。
func route(f flow) (string, string) {
	if f.ciio || f.important {
		return "ASSESSMENT", "reg7"
	}
	if f.pi >= 1000000 || f.sensitive >= 10000 {
		return "ASSESSMENT", "reg7"
	}
	if f.pi >= 100000 || f.sensitive > 0 {
		return "CONTRACT_OR_CERT", "reg8"
	}
	if f.pi > 0 {
		return "EXEMPT", "reg5.4"
	}
	return "NO_PI", "reg3"
}

func main() {
	cases := []flow{
		{"C1", true, false, 1, 0},
		{"C2", false, false, 99999, 0},
		{"C3", false, false, 100000, 0},
		{"C4", false, false, 1000000, 0},
		{"C5", false, false, 0, 10000},
		{"C6", false, false, 0, 9999},
		{"C7", false, true, 1, 0},
	}
	for _, f := range cases {
		r, why := route(f)
		fmt.Printf("%s ciio=%t important=%t pi=%d sensitive=%d -> %s (%s)\n",
			f.id, f.ciio, f.important, f.pi, f.sensitive, r, why)
	}
	sum := 600000 + 500000 // 同一境外接收方拆两批，各自都不到 100 万
	fmt.Printf("SPLIT 600000+500000=%d -> ASSESSMENT (art20-no-split)\n", sum)
}
