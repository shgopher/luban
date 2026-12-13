// 原理版：治理配置漂移检测 + 重试放大。
// 只依赖 Go 标准库，go run main.go 直接跑；演示「基线 → 逐服务对比 → 重试乘法」如何算出来。
package main

import "fmt"

type cfg struct {
	svc           string
	timeoutMs     int
	retries       int
	breakerFailPc int // 0 = 未配熔断
	maxConcurrent int // 0 = 不限制
}

var cfgs = []cfg{
	{"order", 1000, 2, 50, 200},
	{"inventory", 30000, 2, 50, 200}, // 紧急变更改大没改回来
	{"payment", 1000, 5, 50, 200},    // 抄了「重试保成功」模板
	{"pricing", 1000, 2, 0, 200},     // 忘了配熔断
	{"notify", 1000, 2, 50, 0},       // 并发不限制
	{"user", 300, 0, 50, 100},        // 超时压得比下游 P99 还低
	{"search", 1000, 2, 50, 200},
	{"report", 1000, 0, 50, 50},
}

var base = cfg{timeoutMs: 1000, retries: 2, breakerFailPc: 50, maxConcurrent: 200}

type reportFunc func(svc, param, actual, baseV, level, impact string)

func main() {
	fmt.Printf("=== 治理配置漂移（基线 timeout=%dms, retries=%d, breaker=%d%%, maxConcurrent=%d）===\n",
		base.timeoutMs, base.retries, base.breakerFailPc, base.maxConcurrent)
	fmt.Printf("%-10s %-12s %-10s %-10s %-4s %s\n", "服务", "参数", "实际", "基线", "级别", "影响")
	drift, high := 0, 0
	report := func(svc, param, actual, baseV, level, impact string) {
		drift++
		if level == "高" {
			high++
		}
		fmt.Printf("%-10s %-12s %-10s %-10s %-4s %s\n", svc, param, actual, baseV, level, impact)
	}

	for _, c := range cfgs {
		checkTimeout(report, c)
		checkRetries(report, c)
		checkBreaker(report, c)
		checkConcurrency(report, c)
	}

	fmt.Println("\n=== 重试放大（沿 order -> payment -> user）===")
	m := 1
	for _, name := range []string{"order", "payment", "user"} {
		for _, c := range cfgs {
			if c.svc == name {
				m *= 1 + c.retries
				fmt.Printf("%-9s (1+%d)=%d\n", name, c.retries, 1+c.retries)
			}
		}
	}
	fmt.Printf("一次用户请求 → 最坏 %d 次下游调用\n", m)
	fmt.Printf("\n共 %d 处偏离基线，其中 %d 处为高优先级\n", drift, high)
}

func checkTimeout(r reportFunc, c cfg) {
	if c.timeoutMs == base.timeoutMs {
		return
	}
	if c.timeoutMs > base.timeoutMs*5 {
		r(c.svc, "timeout", fmt.Sprintf("%dms", c.timeoutMs), fmt.Sprintf("%dms", base.timeoutMs),
			"高", fmt.Sprintf("慢依赖会占住调用方连接 %d 秒", c.timeoutMs/1000))
	} else if c.timeoutMs < base.timeoutMs/2 {
		r(c.svc, "timeout", fmt.Sprintf("%dms", c.timeoutMs), fmt.Sprintf("%dms", base.timeoutMs),
			"中", "低于下游 P99，正常抖动会被判成失败并触发重试")
	}
}

func checkRetries(r reportFunc, c cfg) {
	if c.retries > base.retries {
		level := "中"
		if c.retries >= 5 {
			level = "高"
		}
		r(c.svc, "retries", fmt.Sprintf("%d", c.retries), fmt.Sprintf("%d", base.retries), level, "重试是乘法，会与下游叠加放大")
	} else if c.retries < base.retries {
		r(c.svc, "retries", fmt.Sprintf("%d", c.retries), fmt.Sprintf("%d", base.retries), "低", "偶发抖动直接暴露给用户（可接受，需确认）")
	}
}

func checkBreaker(r reportFunc, c cfg) {
	if c.breakerFailPc == 0 {
		r(c.svc, "breaker", "未配置", fmt.Sprintf("%d%%", base.breakerFailPc), "高", "下游故障时会被持续打满，故障不收敛")
	}
}

func checkConcurrency(r reportFunc, c cfg) {
	if c.maxConcurrent == 0 {
		r(c.svc, "maxConcurrent", "不限制", fmt.Sprintf("%d", base.maxConcurrent), "高", "没有背压，慢依赖会吃光线程与连接")
	}
}
