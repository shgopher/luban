// 59 章概论的六笔账：只用标准库、固定输入，输出可逐字复跑。
// 跑法：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"math"
	"sort"
)

// pct 算同口径的百分比变化，before 不能是 0。
func pct(before, after float64) float64 {
	return (after - before) / before * 100
}

// percentile 用线性插值取分位数：xs 必须先升序排好，p 取 0.5 / 0.85 / 0.95。
func percentile(xs []float64, p float64) float64 {
	k := float64(len(xs)-1) * p
	lo, hi := int(math.Floor(k)), int(math.Ceil(k))
	return xs[lo] + (xs[hi]-xs[lo])*(k-float64(lo))
}

func sum(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s
}

func main() {
	round := math.Round

	// [1] 59.1 DORA：120 个提交、46 次部署，窗口 533 小时。
	// 533 ÷ 24 ÷ 7 = 3.1726 周，后面所有“每周”的数都除以它。
	weeks := 533.0 / 24 / 7
	deployFreq := 40 / weeks // 40 次计划内部署
	dedupe := 18 / weeks     // 40 条记录里只有 18 个不同 sha，去重口径
	lead := []float64{2.5, 3.5, 5, 6, 8, 10, 12, 14, 20, 27, 30, 33, 36, 40, 57, 72.56, 73.8, 79.13}
	sort.Float64s(lead)           // 分位数按位置取，先排好
	p85 := percentile(lead, 0.85) // 57 + 0.45×(72.56−57)
	cfrAll := 4.0 / 46 * 100      // 失败部署 / 全部部署
	cfrPlan := 3.0 / 40 * 100     // 只算计划内：分母一换就少 1.2 个点
	recovery := (60.0 + 70.0) / 2 // 4 次恢复 25/60/70/240 分钟的中位数
	rework := 6.0 / 46 * 100      // 计划外部署占全部部署

	// [2] 59.2：176 件 / 95 天；把吞吐分母错写成 84 天，周期会少算约 12%。
	lambdaWeek := 176.0 / 95 * 7                 // 同窗口吞吐 12.97 件/周
	wrongWindow := 7.68 / (176.0 / 84 * 7) * 168 // 84 天窗口 → 88.0 小时
	halfWIP := 99.6 / 2                          // 吞吐不变、在制品减半 → 49.8 小时

	// [3] 59.3：一个季度 120 个缺陷（S1=12、S2=36、S3=72），不改代码只改口径。
	downgradeS2 := int(round(36 * 0.30)) // 10.8 → 11
	hideS3 := int(round(72 * 0.20))      // 14.4 → 14
	downgradeS1 := int(round(12 * 0.10)) // 1.2  → 1
	afterS1 := 12 - downgradeS1
	afterS2 := 36 - downgradeS2 + downgradeS1
	afterS3 := 72 - hideS3 + downgradeS2
	reported := afterS1 + afterS2 + afterS3           // 106
	severe := afterS1 + afterS2                       // 37
	escapeNew := int(round(float64(hideS3) * 0.25))   // 藏起的 14 个里 4 个回来
	incidentNew := int(round(float64(escapeNew) / 3)) // 其中 1 个成为线上事故

	// [4] 59.4：九段价值流，5 段增值、4 段等待；动约束 vs 只提开发速度。
	valueAdd := []float64{4, 16, 2, 8, 1} // 需求澄清、开发、评审、测试、发布
	wait := []float64{96, 24, 12, 48}     // 等排期、等评审、等测试环境、等发布窗口
	vat, total := sum(valueAdd), sum(valueAdd)+sum(wait)
	flowEff := vat / total * 100
	cutConstraint := total - wait[0]/2 // 只把“等排期”砍一半：211 → 163
	cutDev := total - valueAdd[1]/2    // 只把“开发”提速一倍：211 → 203
	// 检测 20% 的改善，每组样本 ≈ 16 × (σ/效应)² = 16 × (0.55/0.20)² = 121。
	sampleN := int(math.Ceil(16*math.Pow(0.55/0.20, 2) - 1e-9))

	// [5] 59.5：20 个需求，增值 943 小时、总 4594 小时；把“就绪”错算成增值。
	flowRaw := 943.0 / 4594 * 100
	flowDrift := (943 + 2190.6) / 4594 * 100

	// [6] 59.6：同一批测试事件，卡片口径 3.5 天、任务口径 1.0 天。
	card := (1.0 + 2 + 3 + 4 + 5 + 6) / 6
	task := 1.0
	queueShare := (card - task) / card * 100 // 卡片时长里排队的占比

	fmt.Printf("[1] 四指标：部署 %.1f 次/周（去重 %.1f）；前置 P85 %.1f 小时；CFR %.1f%%（只算计划内 %.1f%%）；恢复 %d 分钟；返工 %.1f%%\n",
		deployFreq, dedupe, p85, cfrAll, cfrPlan, int(recovery), rework)
	fmt.Printf("[2] 周期：176 件 / 95 天 → λ %.2f 件/周；错用 84 天窗口 → %.1f 小时（%.0f%%）；在制品减半 → %.1f 小时\n",
		lambdaWeek, wrongWindow, pct(99.6, wrongWindow), halfWIP)
	fmt.Printf("[3] 陷阱：报表 %d 个（%.0f%%），严重 %d 个（%.0f%%）；逃逸 8→%d、事故 2→%d\n",
		reported, pct(120, float64(reported)), severe, pct(48, float64(severe)), 8+escapeNew, 2+incidentNew)
	fmt.Printf("[4] 改进：增值 %.0f / 总 %.0f 小时 → 流动效率 %.1f%%；动约束 %.0f 小时（%.1f%%），提开发 %.0f 小时（%.1f%%）；每组需 %d 次部署\n",
		vat, total, flowEff, cutConstraint, pct(total, cutConstraint), cutDev, pct(total, cutDev), sampleN)
	fmt.Printf("[5] 价值流：增值 943 / 总 4594 小时 → %.1f%%；把“就绪”算成增值 → %.1f%%\n",
		flowRaw, flowDrift)
	fmt.Printf("[6] 平台口径：卡片 %.1f 天 vs 任务 %.1f 天；差 %.1f 天，其中排队占 %.0f%%\n",
		card, task, card-task, queueShare)
}
