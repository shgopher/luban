// 14.2 原理版：声明式 diff 引擎。
// Terraform 的 plan 本质是：拿「代码里的期望态」和「state 里的实际态」逐字段比对，
// 按字段属性决定产生哪种动作。这里用 30 多行 Go 把这件事独立跑一遍，不依赖云账号。
package main

import "fmt"

// field 是一个字段的期望值、实际值，以及改它是否必须销毁重建（ForceNew）。
type field struct {
	name     string
	desired  string
	actual   string
	forceNew bool // 云平台不支持原地改的字段，改了只能 replace
}

func main() {
	// 同一个资源 aws_db_instance.orders 的四个字段：前两个不变，后两个变了。
	fields := []field{
		{"engine", "postgres", "postgres", true},
		{"instance_class", "db.r6g.large", "db.r6g.large", true},
		{"multi_az", "true", "false", true}, // 改 ForceNew 字段 → 重建
		{"backup_retention", "14", "7", false}, // 普通字段 → 原地更新
	}

	fmt.Println("== 资源 aws_db_instance.orders 的字段级 diff ==")
	for _, f := range fields {
		switch {
		case f.desired == f.actual:
			fmt.Printf("  = no-op      %-18s %s\n", f.name, f.actual)
		case f.forceNew:
			fmt.Printf("  -/+ replace  %-18s %s -> %s\n", f.name, f.actual, f.desired)
		default:
			fmt.Printf("  ~ update     %-18s %s -> %s\n", f.name, f.actual, f.desired)
		}
	}

	// 资源级动作：期望里有、state 里没有 = 新建；state 里有、期望里没有 = 删除。
	fmt.Println("\n== 资源级 diff ==")
	fmt.Println("  + create     aws_security_group.api   (期望有，state 无)")
	fmt.Println("  - destroy    aws_instance.legacy       (state 有，期望无)")
}
