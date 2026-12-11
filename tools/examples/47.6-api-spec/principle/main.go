// 原理版：把「字段变化」判成「破坏 / 兼容」的判定器。
// 只用标准库，`go run .` 直接跑。它不解析 OpenAPI——解析是生产版（oasdiff）的活，
// 这里只演示最容易出错的那一半：判定规则本身。
package main

import "fmt"

type field struct {
	name     string
	typ      string
	required bool
}

// 判定规则只写在这里。真实项目里这张表会长到十几行，
// 但形状不变：左边是「发现了什么变化」，右边是「旧客户端会不会坏」。
func classify(removed, addedRequired, typeChanged bool) (breaking bool, why string) {
	switch {
	case removed:
		return true, "旧客户端还在读/传这个字段"
	case typeChanged:
		return true, "JSON 解析行为变了"
	case addedRequired:
		return true, "旧客户端不会传，请求被拒"
	default:
		return false, "旧客户端忽略即可"
	}
}

func find(fs []field, name string) (field, bool) {
	for _, f := range fs {
		if f.name == name {
			return f, true
		}
	}
	return field{}, false
}

func main() {
	// 输入：v1 与 v2 的字段清单（等价于 spec 里抽出来的那一层）
	v1 := []field{{"id", "string", true}, {"amount", "int64", true}, {"status", "string", true}, {"remark", "string", false}}
	v2 := []field{{"id", "string", true}, {"amount", "string", true}, {"status", "string", true}, {"created_at", "string", true}}

	breaking, compatible := 0, 0
	for _, f := range v1 {
		nf, ok := find(v2, f.name)
		switch {
		case !ok: // 删字段
			_, why := classify(true, false, false)
			fmt.Printf("[破坏] 删除字段 %s（%s）\n", f.name, why)
			breaking++
		case nf.typ != f.typ: // 改类型
			_, why := classify(false, false, true)
			fmt.Printf("[破坏] 字段 %s 类型 %s → %s（%s）\n", f.name, f.typ, nf.typ, why)
			breaking++
		default:
			fmt.Printf("[兼容] 字段 %s 未变\n", f.name)
			compatible++
		}
	}
	for _, nf := range v2 { // 新增字段：必填破坏，可选兼容
		if _, ok := find(v1, nf.name); ok {
			continue
		}
		if _, why := classify(false, nf.required, false); nf.required {
			fmt.Printf("[破坏] 新增必填字段 %s（%s）\n", nf.name, why)
			breaking++
		} else {
			fmt.Printf("[兼容] 新增可选字段 %s（%s）\n", nf.name, why)
			compatible++
		}
	}

	verdict := "可以原地发版"
	if breaking > 0 {
		verdict = "必须升主版本"
	}
	fmt.Printf("\n结论：破坏 %d 处，兼容 %d 处 → %s\n", breaking, compatible, verdict)
}
