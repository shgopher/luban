// 原理版：把「级别 → 义务 → 证据」三笔账走一遍。固定输入，只用标准库。
package main

import "fmt"

type system struct {
	name      string
	level     int
	auditDays int
	drillDays int
}

// 级别决定三件事：保护方式、要不要备案、多久测评一次。
// 天数按 180 天下限折算「六个月」；法条原文写的是自然月。
func obligation(level int) (protect, record, measure string) {
	switch level {
	case 1:
		return "自主保护", "无需备案", "无需第三方测评"
	case 2:
		return "备案", "二级起 30 日内", "建议每两年一次"
	case 3:
		return "备案", "二级起 30 日内", "每年至少一次第三方测评"
	default:
		return "备案+重点保护", "从严", "按属地口径"
	}
}

func main() {
	items := []system{
		{"内部工具", 1, 30, 400},
		{"一般业务", 2, 200, 80},
		{"支付平台", 3, 180, 95},
	}
	for _, it := range items {
		protect, record, measure := obligation(it.level)
		auditOK := it.auditDays >= 180 // 法条：网络日志留存不少于六个月
		drillOK := it.drillDays <= 90  // 演练窗口：团队自定 90 天
		fmt.Printf("%s L%d 保护=%s 备案=%s 测评=%s 日志=%d天(≥180:%t) 演练=%d天前(≤90:%t)\n",
			it.name, it.level, protect, record, measure, it.auditDays, auditOK, it.drillDays, drillOK)
	}
}
