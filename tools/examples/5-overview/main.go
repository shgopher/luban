package main

import (
	"fmt"
	"math"
)

// 第 5 章概论的五笔尺子：输入全部写死，输出可逐字复算。
// 数字口径分别来自 5.1 / 5.3 / 5.4 / 5.6 / 5.7，不取系统时间、不联网、不用随机数。
func main() {
	// 账 1（5.1 服务模型）：FaaS 为平均并发付费，IaaS 为峰值并发付费。
	avgConcurrent := 100.0
	peakRatio := 10.0
	hoursPerMonth := 730.0
	secondsPerHour := 3600.0
	funcGiB := 0.25
	instanceGiB := 2.0
	instanceUSD := 31.0
	gbSecondUSD := 0.0000166667
	callUSDPerMillion := 0.20
	callSeconds := 0.2

	busySeconds := avgConcurrent * hoursPerMonth * secondsPerHour
	faasGBSecond := busySeconds * funcGiB * gbSecondUSD
	faasCalls := busySeconds / callSeconds / 1e6 * callUSDPerMillion
	faasUSD := faasGBSecond + faasCalls
	peakConcurrent := avgConcurrent * peakRatio
	instances := int(math.Ceil(peakConcurrent * funcGiB / instanceGiB)) // 125.1 台要开 126 台
	iaasUSD := float64(instances) * instanceUSD

	// 稀疏画像：每天只用 2 小时，折算成全月平均并发；IaaS 仍按峰值常备。
	idleAvg := avgConcurrent * 2.0 / 24.0
	idleSeconds := idleAvg * hoursPerMonth * secondsPerHour
	idleFaas := idleSeconds*funcGiB*gbSecondUSD + idleSeconds/callSeconds/1e6*callUSDPerMillion
	idlePeak := 1200.0
	idleInstances := int(math.Ceil(idlePeak * funcGiB / instanceGiB))
	idleIaas := float64(idleInstances) * instanceUSD
	fmt.Printf("[1] 责任边界：峰均比 %.0f×，IaaS 按峰值备 %d 台 $%.0f，FaaS 按均值付 $%.0f；稀疏时 $%.0f 对 $%.2f\n",
		peakRatio, instances, iaasUSD, faasUSD, idleIaas, idleFaas)

	// 账 2（5.3 地域与可用区）：两 AZ 独立，再乘上一个共享单主库。
	nodeAvailability := 0.999
	twoAZ := 1 - math.Pow(1-nodeAvailability, 2)
	withSharedDB := twoAZ * 0.999
	fmt.Printf("[2] 故障域：两 AZ 独立 %.6f%%，共享单主库后 %.4f%%；三副本同 AZ 时一次 AZ 故障丢 3/3\n",
		twoAZ*100, withSharedDB*100)

	// 账 3（5.4 弹性伸缩）：五段延迟相加；需求台数减去配额上限。
	phases := []int{30, 15, 25, 1, 30}
	chaseSeconds := 0
	for _, s := range phases {
		chaseSeconds += s
	}
	pulseSeconds := 120
	need, quota := 9, 4
	fmt.Printf("[3] 弹性：五段延迟 %d+%d+%d+%d+%d=%d 秒；需 %d 台、配额 %d 台、缺口 %d 台；%d 秒脉冲前 %d%% 在追赶\n",
		phases[0], phases[1], phases[2], phases[3], phases[4], chaseSeconds,
		need, quota, need-quota, pulseSeconds, chaseSeconds*100/pulseSeconds)

	// 账 4（5.6 云成本结构）：先算单位成本，再算没贴标签的影子成本。
	novUSD, decUSD := 263.90, 653.08
	novOrders, decOrders := 1_000_000.0, 1_100_000.0
	novUnit := novUSD / novOrders * 1e6
	decUnit := decUSD / decOrders * 1e6
	shadowUSD := 91.28
	fmt.Printf("[4] 成本：账单 %.2f→%.2f（+%.1f%%）、单量 +%.0f%%、单位成本 %.2f→%.4f（+%.1f%%）、影子成本 %.2f（%.1f%%）\n",
		novUSD, decUSD, (decUSD/novUSD-1)*100, (decOrders/novOrders-1)*100,
		novUnit, decUnit, (decUnit/novUnit-1)*100, shadowUSD, shadowUSD/decUSD*100)

	// 账 5（5.7 锁定与迁移）：六层锁定；50 TB 出口费 + 人力 + 双跑。
	layers := []string{"API", "数据", "身份", "网络", "计费", "技能"}
	tb := 50.0
	egressCNY := tb * 1024 * 0.5
	laborCNY := 6.0 * 30000
	dualRunCNY := 2.0 * 30000
	totalCNY := egressCNY + laborCNY + dualRunCNY
	payback := totalCNY / 120000
	fmt.Printf("[5] 锁定：%d 层（%s）；迁移总账 ¥%.0f、年省 ¥120000、回本 %.2f 年\n",
		len(layers), fmt.Sprintf("%v", layers), totalCNY, payback)
}
