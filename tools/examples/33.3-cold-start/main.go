package main

import (
	"fmt"
	"math"
)

const (
	idleTimeoutSec = 600.0 // 实例空闲 10 分钟后被回收
	coldStartMs    = 800.0 // 冷启动耗时
	warmMs         = 12.0  // 热请求耗时
)

func human(sec float64) string {
	switch {
	case sec >= 3600:
		return fmt.Sprintf("%.1f 小时", sec/3600)
	case sec >= 60:
		return fmt.Sprintf("%.1f 分钟", sec/60)
	default:
		return fmt.Sprintf("%.1f 秒", sec)
	}
}

func main() {
	fmt.Printf("=== 冷启动概率 vs 请求率（单实例、泊松到达）===\n")
	fmt.Printf("空闲回收 %.0f 分钟，冷启动 %.0f ms，热请求 %.0f ms\n\n", idleTimeoutSec/60, coldStartMs, warmMs)
	fmt.Printf("%-12s %-12s %-12s %-14s %s\n", "请求率(次/秒)", "平均间隔", "冷启动概率", "平均延迟(ms)", "结论")

	for _, l := range []float64{0.001, 0.005, 0.01, 0.05, 0.1, 1, 5} {
		p := math.Exp(-l * idleTimeoutSec)
		avg := p*coldStartMs + (1-p)*warmMs
		tip := ""
		switch {
		case p > 0.5:
			tip = "过半请求冷启动：FaaS 不适合这个流量"
		case p > 0.05:
			tip = "预置 1 个并发就能消掉大部分"
		case p > 0.001:
			tip = "可接受，配合定时预热"
		default:
			tip = "冷启动可忽略"
		}
		fmt.Printf("%-12.3f %-12s %-12s %-14.1f %s\n",
			l, human(1/l), fmt.Sprintf("%.2f%%", p*100), avg, tip)
	}

	// 反推：把冷启动概率压到 5% 需要多大请求率
	need := -math.Log(0.05) / idleTimeoutSec
	fmt.Printf("\n冷启动概率 ≤ 5%% 需要 λ ≥ %.4f 次/秒（约每 %s 一次请求）\n", need, human(1/need))
	fmt.Printf("把空闲回收时间从 %.0f 分钟调到 15 分钟，同一个函数在 λ=0.001 时冷启动概率从 %.0f%% 降到 %.0f%%\n",
		idleTimeoutSec/60,
		math.Exp(-0.001*idleTimeoutSec)*100,
		math.Exp(-0.001*900)*100)
}
