package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// avg 求平均：把一组延迟相加再除以个数。
func avg(xs []float64) float64 {
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// p99 取第 99 百分位：从小到大排序后取第 ceil(0.99*n) 个（最近秩）。
func p99(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	rank := int(math.Ceil(0.99 * float64(len(s))))
	return s[rank-1]
}

// nfrReady 判一条非功能性需求能不能验收：六个字段都填了才算可测。
func nfrReady(metric, target, load, window, method, owner string) bool {
	return metric != "" && target != "" && load != "" && window != "" && method != "" && owner != ""
}

// hasDigit 判字符串里有没有数字（判「要快」这类模糊词没兜底数字）。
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

type item struct {
	id   string
	days int
}

func sum(items []item) int {
	total := 0
	for _, it := range items {
		total += it.days
	}
	return total
}

func main() {
	// [1] 分类型：三类各归位；用 10 个延迟样本算 p99 判达标没有。
	fmt.Println("[1] 分类型")
	fmt.Println("    功能性需求：30 分钟未支付 → 取消订单 + 释放库存")
	fmt.Printf("    非功能可验收=%v | p99<=200ms @ 100 并发\n", nfrReady("http_server_request_duration_seconds", "p99<=200ms", "100 并发", "5m 窗口", "k6 压测", "交易域"))
	fmt.Println("    约束：订单数据不出境 | negotiable=false")
	xs := []float64{5, 6, 7, 8, 9, 10, 11, 12, 13, 400}
	rank := int(math.Ceil(0.99 * float64(len(xs))))
	fmt.Printf("    延迟 n=%d 平均=%.1fms p99(rank=%d)=%.0fms → 达标=%v\n",
		len(xs), avg(xs), rank, p99(xs), p99(xs) <= 200)

	// [2] 锁口径：同一件事翻译前后各四条，数能判的条数。
	before := []string{"首页要快", "下单接口 p99 < 200ms", "30 分钟未支付自动取消", "订单数据不出境"}
	after := []string{"首屏 LCP < 1.5s @ 4G", "p99 < 200ms @ 100 并发", "30 分钟未支付自动取消", "订单数据不出境 + owner"}
	bf, bn := countIssues(before)
	af, an := countIssues(after)
	fmt.Println("[2] 锁口径")
	fmt.Printf("    翻译前 %d 条：不可验收=%d（模糊=%d 缺负载=%d）\n", len(before), bf+bn, bf, bn)
	fmt.Printf("    翻译后 %d 条：不可验收=%d（模糊=%d 缺负载=%d）\n", len(after), af+an, af, an)

	// [3] 变更标价：先放进容量看超不超，再换出换入，最后看阶段代价。
	baseline := []item{{"REQ-1041", 4}, {"REQ-1042", 3}, {"REQ-1043", 3}}
	capacity, change, swapOut := 10, 3, "REQ-1043"
	direct := sum(baseline) + change
	var kept []item
	for _, it := range baseline {
		if it.id != swapOut {
			kept = append(kept, it)
		}
	}
	kept = append(kept, item{"CR-2026-041", change})
	fmt.Println("[3] 变更标价")
	fmt.Printf("    基线 %d 人日 · 容量 %d 人日 · 新变更 %d 人日\n", sum(baseline), capacity, change)
	fmt.Printf("    直接加：%d+%d=%d，超 %d → 拒绝\n", sum(baseline), change, direct, direct-capacity)
	fmt.Printf("    等量交换：换出 %s，%d-%d+%d=%d，容量余 %d → 放行\n",
		swapOut, sum(baseline), change, change, sum(kept), capacity-sum(kept))
	costs := []int{1, 4, 10, 35, 100}
	names := []string{"需求", "设计", "编码", "测试", "上线后"}
	parts := []string{}
	for i, c := range costs {
		parts = append(parts, fmt.Sprintf("%s=%d", names[i], change*c))
	}
	fmt.Printf("    阶段代价：%s 人日\n", strings.Join(parts, " "))
}
