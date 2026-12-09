// 50.5 告警：燃烧率计算器（原理层）。
//
// 它只做一件事：拿一串「每分钟请求数 / 错误数」，按两个窗口算燃烧率，
// 并给出「该不该叫人」的结论。用它替换固定错误率阈值，就能看到
// 同一个错误率在低峰和高峰为什么不该用同一条线。
package main

import "fmt"

const (
	slo        = 0.999   // SLO：99.9%
	budget     = 1 - slo // 错误预算：0.1%
	fastBurn   = 14.4    // 快烧阈值（1h 窗口，约 2% 预算/小时）
	slowBurn   = 6.0     // 慢烧阈值（6h 窗口，约 5% 预算/6 小时）
	shortWin   = 5       // 短窗口 5 分钟，确认「现在还在烧」
	longWin    = 60      // 长窗口 60 分钟，看趋势
	slowWinMin = 30      // 慢烧的短窗口
)

type minute struct {
	total  float64 // 这一分钟的总请求数
	errors float64 // 其中 5xx 的数量
}

// burnRate 用窗口内「错误比例 / 错误预算」得到倍数。
// 例如错误率 1.44%、预算 0.1% => BR = 14.4。
func burnRate(ms []minute, window int) float64 {
	if len(ms) < window {
		window = len(ms)
	}
	var total, errs float64
	for _, m := range ms[len(ms)-window:] {
		total += m.total
		errs += m.errors
	}
	if total == 0 {
		return 0
	}
	return (errs / total) / budget
}

func decide(br1h, br5m float64) string {
	switch {
	case br1h > fastBurn && br5m > fastBurn:
		return "P1：快烧，叫人"
	case br1h > slowBurn && br5m > 1:
		return "P2：慢烧，开单"
	case br1h > 1:
		return "观察：长窗还背着旧账"
	default:
		return "不告警"
	}
}

// 固定阈值：每分钟错误数 > 50 就叫人。它不看流量，所以低峰漏报、高峰误报。
const fixedErrThreshold = 50

func main() {
	// 三个 90 分钟场景，外加一个「故障已经停了」的场景。
	low, high, healthy, incident := make([]minute, 90), make([]minute, 90), make([]minute, 90), make([]minute, 90)
	for i := 0; i < 90; i++ {
		low[i] = minute{total: 100, errors: 10}        // 低峰：10 个错误/分 = 10%
		high[i] = minute{total: 10000, errors: 100}    // 高峰：100 个错误/分 = 1%
		healthy[i] = minute{total: 10000, errors: 5}   // 高峰：5 个错误/分 = 0.05%
		incident[i] = minute{total: 10000, errors: 5} // 0.05%，正常
	}
	for i := 75; i < 83; i++ { // 第 75~82 分钟：5% 错误，之后恢复
		incident[i] = minute{total: 10000, errors: 500}
	}

	fmt.Println("SLO 99.9%，错误预算 0.1%，快烧阈值 BR=14.4，慢烧阈值 BR=6，固定阈值=50 个错误/分")
	fmt.Println()
	fmt.Printf("%-24s %-10s %-10s %-14s %-7s %-7s %s\n", "场景", "请求/分", "错误/分", "固定阈值", "1h BR", "5m BR", "结论")
	rows := []struct {
		name string
		ms   []minute
	}{
		{"低峰：10 个错误/分", low},
		{"高峰：100 个错误/分", high},
		{"高峰：5 个错误/分", healthy},
		{"故障已停（82 分恢复）", incident},
	}
	for _, r := range rows {
		br1h, br5m := burnRate(r.ms, longWin), burnRate(r.ms, shortWin)
		hit := "不响"
		if r.ms[len(r.ms)-1].errors > fixedErrThreshold {
			hit = "响"
		}
		rate := r.ms[len(r.ms)-1].errors / r.ms[len(r.ms)-1].total * 100
		fmt.Printf("%-24s %-10.0f %-10.0f %-6s(%.2f%%) %-7.1f %-7.1f %s\n",
			r.name, r.ms[0].total, r.ms[len(r.ms)-1].errors, hit, rate, br1h, br5m, decide(br1h, br5m))
	}
}
