// 原理版：一张「字段台账」如何驱动分类、合法性校验、脱敏与删除清单。
// 只用标准库，go run main.go 即可跑；输入写死，输出可直接手算核对。
package main

import (
	"fmt"
	"strings"
)

// Field 是台账里的一行：字段名、分类、合法性基础、是否单独同意、脱敏值、出现的副本。
type Field struct {
	Name, Class, Basis, Mask string
	Consent                  bool
	Copies                   []string
}

func main() {
	book := []Field{
		{"phone", "个人信息", "合同必需", "138****5678", false, []string{"主库", "缓存", "备份", "日志"}},
		{"id_card", "敏感个人信息", "法定义务", "110101********1234", false, []string{"主库", "备份"}},
		{"face", "敏感个人信息", "单独同意", "[已隐藏]", false, []string{"主库", "备份"}},
		{"addr", "个人信息", "合同必需", "北京市海淀区****", false, []string{"主库", "搜索索引", "备份"}},
	}

	// 第一关：合法性校验。敏感字段必须有「单独同意」，face 没取得 → 拦下。
	fmt.Println("== 合法性校验 ==")
	allowed := make([]Field, 0, len(book))
	for _, f := range book {
		ok := true
		why := f.Basis + " 通过"
		if f.Class == "敏感个人信息" && f.Basis == "单独同意" && !f.Consent {
			ok, why = false, "单独同意缺失，拦截"
		}
		if ok {
			allowed = append(allowed, f)
		}
		fmt.Printf("%-8s %-14s basis=%-8s consent=%-5v -> %s\n", f.Name, f.Class, f.Basis, f.Consent, why)
	}

	// 第二关：只展示允许的字段，且值一律用台账里的脱敏模板。
	fmt.Println("== 对外查询（脱敏视图）==")
	for _, f := range allowed {
		fmt.Printf("%s=%s\n", f.Name, f.Mask)
	}

	// 第三关：删除请求——把允许字段的副本取并集，得到「必须删干净」的清单。
	seen := map[string]bool{}
	var checklist []string
	for _, f := range allowed {
		for _, c := range f.Copies {
			if !seen[c] {
				seen[c] = true
				checklist = append(checklist, c)
			}
		}
	}
	fmt.Println("== 删除清单（字段级副本并集）==")
	fmt.Println(strings.Join(checklist, " → "))
	fmt.Printf("字段 %d 个，放行 %d 个，需删除副本 %d 处\n", len(book), len(allowed), len(checklist))
}
