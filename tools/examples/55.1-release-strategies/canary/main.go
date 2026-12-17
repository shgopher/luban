// 自动金丝雀分析：按同一时间窗比较基线版和金丝雀版的错误率与 P95 延迟。
package main

import (
	"fmt"
	"os"
)

type window struct {
	Name     string
	Requests int
	Errors   int
	P95ms    float64
}

type decision struct {
	verdict string // PROMOTE / HOLD / ROLLBACK
	reasons []string
}

func analyze(base, canary window) decision {
	if canary.Requests < 200 {
		return decision{"HOLD", []string{fmt.Sprintf("样本不足: %d < 200，继续观察", canary.Requests)}}
	}
	baseErr := float64(base.Errors) / float64(base.Requests) * 100
	canErr := float64(canary.Errors) / float64(canary.Requests) * 100
	p95Ratio := canary.P95ms / base.P95ms
	var reasons []string
	if canErr > baseErr+0.5 || canErr > 2.0 {
		reasons = append(reasons, fmt.Sprintf("错误率 %.2f%% > 基线 %.2f%% + 0.5pp 或 > 2%%", canErr, baseErr))
	}
	if p95Ratio > 1.20 {
		reasons = append(reasons, fmt.Sprintf("P95 %.1fms 是基线的 %.2f 倍 > 1.20", canary.P95ms, p95Ratio))
	}
	if len(reasons) > 0 {
		return decision{"ROLLBACK", reasons}
	}
	return decision{"PROMOTE", []string{fmt.Sprintf("错误率 %.2f%%（基线 %.2f%%），P95 比 %.2f，样本充足", canErr, baseErr, p95Ratio)}}
}

func main() {
	base := window{"baseline", 10000, 50, 120}
	cases := []window{
		{"canary-bad", 600, 27, 140},
		{"canary-ok", 500, 3, 126},
		{"canary-low-traffic", 120, 1, 125},
	}
	anyRollback := false
	for _, c := range cases {
		d := analyze(base, c)
		fmt.Printf("%-18s req=%-5d err=%.2f%% p95=%.1fms => %-8s %v\n",
			c.Name, c.Requests, float64(c.Errors)/float64(c.Requests)*100, c.P95ms, d.verdict, d.reasons)
		if d.verdict == "ROLLBACK" {
			anyRollback = true
		}
	}
	if anyRollback {
		os.Exit(1)
	}
}
