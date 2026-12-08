// 35.2 SLA / SLO / SLI / 错误预算 的配套演示。
//
// 所有数字都由下面的常量与公式直接算出，不依赖机器性能：
// 换机器、换 Go 版本、换时区，输出完全一致。
//
// 口径约定（与正文一致）：
//   - 一个月按 30 天 = 43200 分钟；一年按 365 天 = 525600 分钟。
//   - 月预算按 30 天算，年停机按 365 天算（和 35.1 的年停机数字对得上）。
package main

import (
	"fmt"
	"math"
)

const (
	monthDays = 30
	monthMin  = float64(monthDays * 24 * 60) // 43200
	yearMin   = float64(365 * 24 * 60)       // 525600
	reqPerMin = 600.0                        // 每分钟用户请求数（不含健康检查）

	sla   = 0.999  // 合同线：跌破就要赔钱
	slo   = 0.9995 // 内部线：跌破就冻结发布
	alert = 0.9997 // 告警线：跌破就叫人起床
)

// downMin 返回窗口内允许的停机分钟数：(1-A) × 窗口。
func downMin(a float64, window float64) float64 { return (1 - a) * window }

func main() {
	fmt.Printf("口径：一个月 %.0f 分钟、一年 %.0f 分钟、每分钟 %.0f 个用户请求\n\n",
		monthMin, yearMin, reqPerMin)

	// ---------------------------------------------------------------- 1
	fmt.Println("== 1. 先把 SLO 换成这个月的错误预算 ==")
	budgetMin := downMin(slo, monthMin)
	totalReq := reqPerMin * monthMin
	fmt.Printf("SLO %.4f%% → 月预算 %.1f 分钟 = 可失败 %.0f 个请求（总请求 %.0f）\n\n",
		slo*100, budgetMin, budgetMin*reqPerMin, totalReq)

	// ---------------------------------------------------------------- 2
	fmt.Println("== 2. 一个月里发生的四起故障 ==")
	type outage struct {
		day    int
		durMin float64
		name   string
	}
	events := []outage{
		{3, 12, "主库切换"},
		{11, 4, "发布回滚"},
		{18, 2, "网络抖动"},
		{24, 6, "缓存雪崩"},
	}
	var down float64
	for _, e := range events {
		down += e.durMin
		left := budgetMin - down
		state := "正常"
		switch {
		case left < 0:
			state = "已透支"
		case left < budgetMin*0.2:
			state = "冻结"
		}
		fmt.Printf("第 %2d 天 %-8s %4.0f 分钟 → 累计 %4.1f 分，剩余 %5.1f 分（%s）\n",
			e.day, e.name, e.durMin, down, left, state)
	}
	avail := 1 - down/monthMin
	fmt.Printf("合计停机 %.0f 分钟 → SLI = %.4f%%（预算 %.1f 分钟，用掉 %.1f%%）\n\n",
		down, avail*100, budgetMin, down/budgetMin*100)

	// ---------------------------------------------------------------- 3
	fmt.Println("== 3. 同一场故障，两种统计口径 ==")
	// 故障期间每分钟 600 个请求的去向：5% 命中本地缓存、40% 拿到 500、55% 客户端超时。
	const cacheHit, got500, timedOut = 0.05, 0.40, 0.55
	badServer := reqPerMin * down * got500
	badClient := reqPerMin * down * (got500 + timedOut)
	kinds := []struct {
		name string
		bad  float64
	}{
		{"服务端只数 5xx", badServer},
		{"调用方观测（5xx + 超时）", badClient},
	}
	for _, k := range kinds {
		a := 1 - k.bad/totalReq
		fmt.Printf("%s：坏请求 %.0f 个 → SLI %.4f%%，预算用掉 %.1f%%（%s）\n",
			k.name, k.bad, a*100, k.bad/(budgetMin*reqPerMin)*100, verdict(a))
	}
	fmt.Printf("故障期间 %.0f%% 的请求命中本地缓存，两种口径都算它们成功——差异全在分子上。\n\n",
		cacheHit*100)

	// ---------------------------------------------------------------- 4
	fmt.Println("== 4. 候选目标换算成月停机，再挑一条（缓冲带）==")
	for _, target := range []float64{sla, slo, alert} {
		fmt.Printf("%.4f%% → 月停机 %.1f 分钟\n", target*100, downMin(target, monthMin))
	}
	fmt.Printf("SLA 与 SLO 之间留 %.1f 分钟，SLO 与告警线之间留 %.1f 分钟\n\n",
		downMin(sla, monthMin)-downMin(slo, monthMin), downMin(slo, monthMin)-downMin(alert, monthMin))

	// ---------------------------------------------------------------- 5
	fmt.Println("== 5. 燃烧率：同一个 12 分钟故障，四个窗口读出四个数 ==")
	cfgs := []struct {
		name  string
		errRt float64
	}{
		{"5 分钟窗口（故障正在发生）", 1.0},
		{"1 小时窗口（含这 12 分钟）", 12.0 / 60.0},
		{"6 小时窗口（含这 12 分钟）", 12.0 / 360.0},
		{"30 天窗口（整月平均）", down / monthMin},
	}
	for _, w := range cfgs {
		br := w.errRt / (1 - slo)
		fmt.Printf("%s：错误率 %.2f%% → 燃烧率 %.1fx，按这个速度 %.1f 小时烧完月预算\n",
			w.name, w.errRt*100, br, (monthMin/60)/br)
	}
	fmt.Println("（燃烧率 = 窗口内错误率 ÷ (1−SLO)；1 小时烧掉的预算 = 燃烧率 ÷ 720）")
	fmt.Println("\n常见起点（SRE Workbook 多窗口表，SLO 99.95% 时）：")
	for _, t := range []struct {
		name string
		br   float64
	}{
		{"快烧 1h，1 小时内烧掉 2% 预算", 14.4},
		{"慢烧 6h，6 小时内烧掉 5% 预算", 6},
		{"枯竭 3d，3 天内烧掉 10% 预算", 1},
	} {
		fmt.Printf("  %s：阈值 = %.1f × %.3f%% = %.3f%% 错误率\n",
			t.name, t.br, (1-slo)*100, t.br*(1-slo)*100)
	}
	fmt.Println()

	// ---------------------------------------------------------------- 6
	fmt.Println("== 6. 串联依赖：整体 99.9% 怎么拆给 n 个依赖 ==")
	for _, n := range []int{1, 2, 3, 5, 10, 20} {
		d := math.Pow(sla, 1/float64(n))
		fmt.Printf("%2d 个串联 → 每个至少 %.4f%%（月停机 %.1f 分钟）\n", n, d*100, downMin(d, monthMin))
	}
	back := math.Pow(0.9999, 10)
	fmt.Printf("反过来验算：10 个各 99.99%% 相乘 = %.4f%%（年停机 %.1f 小时）\n",
		back*100, downMin(back, yearMin)/60)
	flat := math.Pow(0.999, 10)
	fmt.Printf("冲突现场：10 个各 99.9%% 相乘 = %.4f%%（年停机 %.1f 小时）\n\n",
		flat*100, downMin(flat, yearMin)/60)

	// ---------------------------------------------------------------- 7
	fmt.Println("== 7. 把错误预算按调用占比分给依赖 ==")
	deps := []struct {
		name  string
		share float64
	}{{"搜索", 0.60}, {"推荐", 0.25}, {"风控", 0.10}, {"其他", 0.05}}
	for _, d := range deps {
		b := budgetMin * d.share
		fmt.Printf("%s 占比 %2.0f%% → 预算 %5.2f 分钟/月 → 折算可用性 %.4f%%\n",
			d.name, d.share*100, b, (1-b/monthMin)*100)
	}
	fmt.Println("\n共享依赖的记账陷阱：一个 DB 挂 10 分钟，5 个上游各自记 10 分钟")
	fmt.Printf("时钟上只过了 10 分钟，账本上却记了 50 分钟（5 × 10）\n\n")

	// ---------------------------------------------------------------- 8
	fmt.Println("== 8. SLA 赔付：它是保险，不是承诺 ==")
	const (
		fee        = 100.0 // 月费，万元
		pBreach    = 0.05  // 每月违约概率
		payoutRate = 0.10  // 违约赔月费的 10%
		lossPerHr  = 20.0  // 每小时停机损失，万元
		outagesYr  = 12.0  // 每年故障次数
		eachMin    = 20.0  // 每次故障的时长，分钟
	)
	expect := 12 * pBreach * payoutRate * fee
	realLoss := outagesYr * (eachMin / 60) * lossPerHr
	fmt.Printf("单次赔付上限 %.0f 万，年期望赔付 %.1f 万\n", fee*payoutRate, expect)
	fmt.Printf("年真实损失 %.0f 万，赔付覆盖 %.1f%%\n\n", realLoss, expect/realLoss*100)

	// ---------------------------------------------------------------- 9
	fmt.Println("== 9. 多买一个 9 的单价（年按 365 天）==")
	for _, c := range []struct{ from, to, cost float64 }{
		{0.999, 0.9999, 60}, {0.9999, 0.99999, 240},
	} {
		gainH := (downMin(c.from, yearMin) - downMin(c.to, yearMin)) / 60
		fmt.Printf("%.5f → %.5f：年停机减少 %.2f 小时，年成本 +%.0f 万 → 每减少 1 小时 %.1f 万\n",
			c.from, c.to, gainH, c.cost, c.cost/gainH)
	}
	fmt.Println("决策判据：每小时停机损失 × 年减少停机小时 > 增量成本？")
	fmt.Printf("  %.0f 万/小时 × %.2f 小时 = %.1f 万 > 60 万 → 99.99%% 划算\n", lossPerHr, 7.88, lossPerHr*7.88)
	fmt.Printf("  %.0f 万/小时 × %.2f 小时 = %.1f 万 < 240 万 → 99.999%% 不划算\n", lossPerHr, 0.79, lossPerHr*0.79)
}

// verdict 把可用性对照 SLO，返回「达标」还是「超预算」。
func verdict(a float64) string {
	if a >= slo {
		return "达标"
	}
	return "超预算"
}
