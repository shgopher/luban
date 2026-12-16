// 第一篇 · 需求（架构的输入）概论：三把尺子（说得清 / 划得清 / 算得清）收在一处。
// 输入全部取自第 1–4 章各节已验证的算例，冻结为教学常量；改输入重跑即可看见结论怎么动。
// 只用 Go 标准库，不联网、不取系统时间、不用随机数；GO111MODULE=off go run main.go。
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// nfrReady 判一条非功能性需求能不能验收：六个字段都填了才算可测。
func nfrReady(metric, target, load, window, method, owner string) bool {
	return metric != "" && target != "" && load != "" && window != "" && method != "" && owner != ""
}

// p99 取第 99 百分位：从小到大排序后取第 ceil(0.99*n) 个（最近秩）。
func p99(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	rank := int(math.Ceil(0.99 * float64(len(s))))
	return s[rank-1]
}

// hasDigit 判字符串里有没有数字（判「快 / 稳」这类模糊词没兜底数字）。
func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// hasPercentile 判字符串里有没有分位词 p99 / p95（小写匹配）。
func hasPercentile(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "p99") || strings.Contains(low, "p95")
}

// countIssues 数一批需求里两类欠账：模糊无数字、分位缺负载。
func countIssues(lines []string) (fuzzy, noLoad int) {
	for _, s := range lines {
		if !hasDigit(s) && (strings.Contains(s, "快") || strings.Contains(s, "稳")) {
			fuzzy++
		}
		if hasPercentile(s) && !strings.Contains(s, "并发") {
			noLoad++
		}
	}
	return
}

// avg 求平均：把一组延迟相加再除以个数。
func avg(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// npv 把逐年现金流按折现率折到今天再加总，t=0 的投入不折现。
func npv(flows []float64, rate float64) float64 {
	total := 0.0
	for t, cf := range flows {
		total += cf / math.Pow(1+rate, float64(t))
	}
	return total
}

func main() {
	fmt.Println("第一篇 需求（架构的输入）· 三把尺子（教学模型，输入见正文）")

	// [尺子一] 说得清：口语锁成能验收的判据。
	ready := nfrReady("http_server_request_duration_seconds", "p99<=200ms", "100 并发", "5m 窗口", "k6 压测", "交易域")
	xs := []float64{5, 6, 7, 8, 9, 10, 11, 12, 13, 400}
	rank := int(math.Ceil(0.99 * float64(len(xs))))
	before := []string{"首页要快", "下单接口 p99 < 200ms", "30 分钟未支付自动取消", "订单数据不出境"}
	after := []string{"首屏 LCP < 1.5s @ 4G", "p99 < 200ms @ 100 并发", "30 分钟未支付自动取消", "订单数据不出境 + owner"}
	bf, bn := countIssues(before)
	af, an := countIssues(after)
	fmt.Println("尺子一 说得清：模糊口语 → 带数字和前提的判据")
	fmt.Printf("       非功能六字段齐 → 可验收=%t\n", ready)
	fmt.Printf("       延迟 n=%d 平均=%.1fms p99(rank=%d)=%.0fms > 200ms → 达标=%t\n",
		len(xs), avg(xs), rank, p99(xs), p99(xs) <= 200)
	fmt.Printf("       翻译前 %d 条判不了（模糊=%d 缺负载=%d）→ 翻译后 %d 条判不了\n", bf+bn, bf, bn, af+an)

	// [尺子二] 划得清：能力切成边界，红线分级。
	mapped, unmapped, declared := 7, 2, 6
	cross, total, gate := 4, 5, 60
	ratio := 100 * cross / total
	verdict := "通过"
	if ratio > gate {
		verdict = "需重组"
	}
	fmt.Println("尺子二 划得清：业务切成边界，红线定出级别")
	fmt.Printf("       能力已映射 %d / 无主 %d，声明边界 %d 个\n", mapped, unmapped, declared)
	fmt.Printf("       跨边界流转 %d/%d=%d%% > 判据 %d%% → %s\n", cross, total, ratio, gate, verdict)
	piA, piB, threshold := 600000, 500000, 1000000
	fmt.Printf("       出境拆成 %d+%d=%d ≥ 门槛 %d → 评估（拆分规避无效）\n", piA, piB, piA+piB, threshold)

	// [尺子三] 算得清：变更代价与投入产出折成账。
	change := 3
	steps := []string{"需求", "设计", "编码", "测试", "上线后"}
	mults := []int{1, 4, 10, 35, 100}
	parts := make([]string, len(steps))
	for i, m := range mults {
		parts[i] = fmt.Sprintf("%s=%d", steps[i], change*m)
	}
	fmt.Println("尺子三 算得清：变更与投入都折成能算的账")
	fmt.Printf("       同一条 %d 人日变更的阶段代价：%s 人日\n", change, strings.Join(parts, " "))
	fmt.Printf("       三年账：自建 1750.4 / 买 1965.0 / 复用 590.8 万，回本第 26 月\n")
	fmt.Printf("       NPV([-40,30,30,30], 10%%)=%.4f 万\n", npv([]float64{-40, 30, 30, 30}, 0.10))
}
