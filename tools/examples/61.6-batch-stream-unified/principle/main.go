// 原理版：批流一体的三条曲线 —— 迟到事件的时点漂移、批/流成本交叉点、增量 vs 全量。
// 运行：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"math/rand"
	"strings"
)

func dw(s string) int { // 中文字符在终端占 2 列，用于对齐输出
	n := 0
	for _, r := range s {
		if r > 0x2E80 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func pad(s string, w int) string {
	if n := w - dw(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func comma(v float64) string { // 把整数金额格式化成 1,234,567
	s := fmt.Sprintf("%.0f", v)
	neg := ""
	if strings.HasPrefix(s, "-") {
		neg, s = "-", s[1:]
	}
	var b []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ',')
		}
		b = append(b, c)
	}
	return neg + string(b)
}

func row(cells []string, widths []int) string {
	out := make([]string, len(cells))
	for i := range cells {
		out[i] = pad(cells[i], widths[i])
	}
	return strings.TrimRight(strings.Join(out, "  "), " ")
}

func main() {
	const (
		evPerSec    = 1000 // 每秒事件数
		bytesPerEv  = 1000 // 落湖后每事件 1000B（压缩 Parquet）
		amount      = 100  // 客单价 100 元
		hours       = 3600 // 一小时窗口的秒数
		lateMax     = 600  // 最晚迟到 600s
		lateRatio   = 0.05 // 5% 事件迟到
		daySec      = 86400
		jobFixed    = 6.0  // 每次批作业固定成本：申请+调度+初始化，元
		scanYuanGB  = 0.02 // 每 GB 扫描+计算，元
		scanGBPS    = 2.0  // 批扫描吞吐，GB/s（50 节点 x 40MB/s）
		streamYuanH = 30.0 // 流作业常驻成本，元/小时（8vCPU/32GB）
		historyDays = 180  // 历史保留 180 天
	)
	dayGB := float64(evPerSec) * daySec * bytesPerEv / 1e9 // 86.4 GB/天

	// 1) 口径漂移：同一窗口里的迟到事件，按不同关窗时点读到的值不同
	rng := rand.New(rand.NewSource(7))
	arrival := make([]float64, hours+lateMax+1) // arrival[t] = 第 t 秒到达、事件时间落在窗口内的金额
	onTime := float64(evPerSec) * (1 - lateRatio)
	lateN := int(float64(evPerSec) * lateRatio)
	total := 0.0
	for et := 0; et < hours; et++ {
		arrival[et] += onTime * amount
		total += onTime * amount
		for i := 0; i < lateN; i++ { // 迟到事件：事件时间 et，到达时间 et+d
			arrival[et+rng.Intn(lateMax)+1] += amount
			total += amount
		}
	}
	pref := make([]float64, len(arrival))
	s := 0.0
	for i, a := range arrival { // 前缀和：valueBy(t)=截至第 t 秒已到达的金额
		s += a
		pref[i] = s
	}
	valueBy := func(t int) float64 {
		if t >= len(pref) {
			t = len(pref) - 1
		}
		return pref[t]
	}

	fmt.Println("== 1) 同一窗口、同一指标：不同关窗口径的结果 ==")
	fmt.Printf("事件时间窗口 [0,3600)s，T+1 全量算出的总额 = %s 元\n", comma(total))
	fmt.Println(row([]string{"关窗口径", "看板时点(s)", "指标值(元)", "差异"}, []int{26, 12, 14, 8}))
	cases := []struct {
		name string
		t    int
	}{
		{"批 T+1 全量重算", hours + 1800},
		{"流 水位10s 无容错", hours + 10},
		{"流 水位60s 无容错", hours + 60},
		{"流 水位600s 无容错", hours + 600},
		{"流 水位10s+upsert 关窗时", hours + 10},
		{"流 水位10s+upsert 收敛后", hours + 600},
	}
	for _, c := range cases {
		v := valueBy(c.t)
		fmt.Println(row([]string{c.name, fmt.Sprintf("%d", c.t), comma(v), fmt.Sprintf("%.2f%%", (v/total-1)*100)}, []int{26, 12, 14, 8}))
	}
	miss := total - valueBy(hours+10)
	fmt.Printf("水位 10s 少算 %s 元；把水位拉到 600s 只买到 %.2f%% 的修正，却让看板晚 %d s\n",
		comma(miss), miss/total*100, 600-10)

	// 2) 新鲜度 vs 成本曲线
	fmt.Println("\n== 2) 新鲜度 / 日成本曲线（日增 86.4GB；批只扫新增窗口） ==")
	fmt.Println(row([]string{"配置", "最坏新鲜度", "每日次数", "单次成本(元)", "日成本(元)"}, []int{20, 12, 10, 13, 10}))
	fmt.Println(row([]string{"流 常驻 + 水位10s", "11s", "—", "—", comma(24 * streamYuanH)}, []int{20, 12, 10, 13, 10}))
	for _, iv := range []int{60, 15, 5, 1} {
		n := daySec / (iv * 60)
		scanGB := dayGB * float64(iv*60) / daySec // 每次只扫新增窗口
		per := jobFixed + scanGB*scanYuanGB
		fmt.Println(row([]string{
			fmt.Sprintf("批 每 %d 分钟", iv),
			fmt.Sprintf("%ds", iv*60+180),
			fmt.Sprintf("%d", n),
			fmt.Sprintf("%.3f", per),
			comma(float64(n) * per),
		}, []int{20, 12, 10, 13, 10}))
	}
	fixedRatio := jobFixed / (jobFixed + dayGB/24*scanYuanGB)
	fmt.Printf("每小时批的固定成本占比 = %.1f%%；频率翻倍，新鲜度收益递减、日成本近似翻倍\n", fixedRatio*100)
	// 批日成本 = 86400/T*固定 + 日增*T/86400*单价；流日成本 = 24*小时单价；解出两者相等的 T
	tStar := jobFixed * daySec / (24*streamYuanH - dayGB*scanYuanGB)
	fmt.Printf("成本交叉点：批间隔 %.0fs（%.1f 分钟）时两条成本线相等；比这更快，常驻流更便宜\n", tStar, tStar/60)

	// 3) 增量合并 vs 全量重算
	fmt.Println("\n== 3) 增量合并 vs 全量重算（历史 180 天，日增 86.4GB） ==")
	histGB := dayGB * historyDays
	incGB := dayGB*2 + 4 // 当日分区 + 前一日回刷 + 4GB 聚合表
	cost := func(gb float64) float64 { return gb*scanYuanGB + jobFixed }
	secs := func(gb float64) float64 { return gb/scanGBPS + 60 } // 扫描 + 60s 调度/提交
	fmt.Println(row([]string{"  方案", "扫描量(GB)", "耗时", "成本(元)"}, []int{18, 13, 9, 9}))
	fmt.Println(row([]string{"  全量重算", fmt.Sprintf("%.1f", histGB), fmt.Sprintf("%.2fh", secs(histGB)/3600), comma(cost(histGB))}, []int{18, 13, 9, 9}))
	fmt.Println(row([]string{"  增量合并", fmt.Sprintf("%.1f", incGB), fmt.Sprintf("%.1fm", secs(incGB)/60), fmt.Sprintf("%.2f", cost(incGB))}, []int{18, 13, 9, 9}))
	fmt.Printf("  扫描量比 %.1fx，成本比 %.1fx，耗时比 %.1fx\n", histGB/incGB, cost(histGB)/cost(incGB), secs(histGB)/secs(incGB))
	dailyAll := cost(histGB) * 30
	incMonthly := cost(incGB)*30 + cost(histGB)
	fmt.Printf("  每天全量 = %s 元/月；增量 + 每月一次全量对账 = %s 元/月，省 %.1f%%\n",
		comma(dailyAll), comma(incMonthly), (1-incMonthly/dailyAll)*100)
}
