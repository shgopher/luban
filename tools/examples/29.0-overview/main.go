package main

import "fmt"

func main() {
	fmt.Println("第 29 章三笔账（教学模型，输入见正文）")

	// 账一：20 个字段的使用率与两两重叠，输入与 29.1 的字段账同源。
	fields := 20
	sharedByThree := 4
	avgUsed := 9.25
	common, catalog, marketing := 10, 12, 12
	union := catalog + marketing - common
	fmt.Printf("账一 模型边界：%d 字段中 %d 个被 ≥3 方共用（%d%%），平均 %.2f/%d（%.0f%%）；catalog∩marketing=%d/%d=%.2f\n",
		fields, sharedByThree, 100*sharedByThree/fields, avgUsed, fields, 100*avgUsed/float64(fields), common, union, float64(common)/float64(union))

	// 账二：明细与总价必须同时成立；版本号把静默覆盖变成显式冲突。
	lineSum, total, added := 2*30+1*69, 129, 30
	fmt.Printf("账二 事务边界：明细 2×30+1×69=%d，总价=%d；加 %d 元后明细=%d、总价不跟着改仍是 %d（不变量被破坏）\n",
		lineSum, total, added, lineSum+added, total)
	fmt.Println("账二 重试：cmd1 v1→v2 写 159；cmd2 持 v1 写命中 0 行；重载 v2 再写→v3，两笔改动都留下")
	txMs := 10.0
	limit := 1000.0 / txMs
	fmt.Printf("账二 吞吐：单聚合上限 1/事务时长，%.0fms → %.0f 次/秒；100 台机器仍是 %.0f 次/秒\n", txMs, limit, limit)

	// 账三：6 个上下文要不要拆 6 个服务，用 20 次提交的共变率与运维账复核。
	contexts, trade, pricing, both := 6, 11, 9, 6
	smaller := pricing
	if trade < smaller {
		smaller = trade
	}
	covary := float64(both) / float64(smaller)
	fmt.Printf("账三 服务边界：%d 上下文默认 %d 服务、%d 条跨服务链路、%d 份运维资产（%d×%d）；pricing×trade=%d/%d=%.2f，三个独立信号都不成立 → 先模块化单体\n",
		contexts, contexts, contexts-1, contexts*contexts, contexts, contexts, both, smaller, covary)
}
