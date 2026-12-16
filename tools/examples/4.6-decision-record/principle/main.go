// 原理版：决策台账判定器。纯标准库，固定 5 条决策，回答「可逆门判据、唯一 D、失效条件」怎么动。
package main

import "fmt"

type decision struct {
	id       string
	reversible bool // true=双向门（撤回快），false=单向门
	deciders int    // 最终拍板人数，必须恰好 1
	agrees   int    // 有否决权人数，必须 ≤ 2
	invalid  string // 失效条件，看得见的反例才写
	hit      bool   // 当前是否已经触发失效条件
}

// gate 按三层判定：先门类型，再 D/A 人数，最后失效条件。
// 返回 it 是否需要重开评审。
func gate(it decision) string {
	if !it.reversible {          // ① 单向门才需要完整台账
		if it.deciders != 1 { return "重开：D 不是恰好 1" }
		if it.agrees > 2 { return "重开：A 超过 2" }
		if it.invalid == "" { return "重开：缺失效条件" }
	}
	if it.hit { return "复核：失效条件已触发" }
	return "生效"
}

func main() {
	items := []decision{
		{"D-041 换日志库", true, 1, 0, "性能不达标", false},
		{"D-042 改内部接口", true, 1, 0, "调用方超过 5 个", false},
		{"D-043 选主数据库", false, 1, 2, "单表超过 10 亿行且 P99>200ms", false},
		{"D-044 定分片键", false, 2, 1, "", false},
		{"D-045 定计费模型", false, 1, 2, "单一租户占比>60%", true},
	}
	fmt.Println("决策                门       D  A  失效条件  当前判定")
	for _, it := range items {
		door := "双向"; if !it.reversible { door = "单向" }
		inv := "空"; if it.invalid != "" { inv = "有" }
		fmt.Printf("%-18s %s   %d  %d  %s        %s\n", it.id, door, it.deciders, it.agrees, inv, gate(it))
	}
	fmt.Println("合计 5 条：双向 2 单向 3；生效 3 复核 1 重开 1")
}
