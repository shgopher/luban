// 原理版：六道闸只认证据，不认「已完成」这句话。
// 输入是固定账本，输出能和正文的手算表逐格对齐；不依赖任何外部组件。
package main

import "fmt"

type gate struct {
	name string
	want int
	got  int
	why  string
}

func (g gate) ok() bool { return g.got >= g.want }

func report(title string, gs []gate) int {
	passed := 0
	fmt.Printf("[%s]\n", title)
	fmt.Printf("%-8s %-8s %-28s %s\n", "闸门", "证据", "构成", "判定")
	for _, g := range gs {
		if g.ok() {
			passed++
		}
		verdict := "拦下"
		if g.ok() {
			verdict = "通过"
		}
		fmt.Printf("%-8s %2d/%-2d   %-28s %s\n", g.name, g.got, g.want, g.why, verdict)
	}
	fmt.Printf("合计 %d/%d 道闸通过\n", passed, len(gs))
	return passed
}

func main() {
	good := []gate{
		{"PRD", 11, 11, "9 段 + 批准 + 1 条验收"},
		{"设计", 2, 2, "Rationale + 被放弃方案"},
		{"SPEC", 2, 2, "TBD 0 + 映射达标 1"},
		{"Issue", 2, 2, "2 张卡都有验收"},
		{"PLAN", 4, 4, "3 个文件 + 验收"},
		{"留痕", 5, 5, "Walkthrough 1 + note-it 4"},
	}
	bad := append([]gate(nil), good...)
	bad[1].got = 1 // 只删设计文档里的「被放弃方案」

	report("六道闸全齐", good)
	fmt.Println()
	report("只删掉设计文档的被放弃方案", bad)
	fmt.Println()
	fmt.Printf("代价账：PRD 31 行时拦下；写完 200 行代码再拦，200/31 = %.2f 倍（示例约定，不是实测）\n", float64(200)/31)
	fmt.Println("下一步：第二组在设计闸就停，不进 Issue、不进代码。")
}
