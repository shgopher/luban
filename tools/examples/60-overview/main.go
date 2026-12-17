// 60 章概论的七笔账：固定输入、只用标准库，输出可逐字复跑。
// 跑法：GO111MODULE=off go run main.go
package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// stdDev 算总体标准差（除以个数）：20 行以内手算也能对齐。
func stdDev(xs []float64) float64 {
	m := mean(xs)
	v := 0.0
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return math.Sqrt(v / float64(len(xs)))
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func comma(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func main() {
	// [1] 60.1 分层：两个 GMV 的差、五跳预算、规则门禁。
	gmvDiff := 1206 - 984
	hops := 5 + 15 + 30 + 30 + 5
	checks := 7*4 + 6
	score := 100 - 4*6 - 2*1

	// [2] 60.2 数仓四层：订单数据从 ODS 收敛到 ADS。
	odsRows, dwdOrders := 16, 8
	gmv, net, refund := 310.0, 100.0, 210.0
	totalGMV, totalNet, directODS := 1020.0, 660.0, 1970.0
	refundRate := refund / gmv
	inflate := (directODS - totalGMV) / totalGMV * 100

	// [3] 60.3 湖仓：快照、回滚恢复与过期。
	s1Rows, s4Rows := 3, 6
	rollbackRows, restoreRows := 3, 6
	snapsBefore, snapsAfter, rowsAfterExpire := 5, 1, 6

	// [4] 60.4 元数据：表级血缘与列级影响面。
	tables, columns, edges, impact, colImpact := 7, 22, 5, 3, 3
	edgesUnresolved, impactUnresolved := 4, 2

	// [5] 60.5 质量：通过率、D25 的两个检测器、注入异常计数。
	rules, passed := 1200, 1176
	window := []float64{1001, 996, 3000, 1012, 988, 997, 1003, 600}
	m, sd := mean(window), stdDev(window)
	z25 := (m - 600) / sd
	med := median(window)
	dev := make([]float64, len(window))
	for i, x := range window {
		dev[i] = math.Abs(x - med)
	}
	robustZ := math.Abs(600-med) / (1.4826 * median(dev))

	// [6] 60.6 权限：4 行订单、两种写法与验收用例。
	rowsTotal, injectedRows, boundRows := 4, 4, 0
	cases, passedCases, analystRows, noTenantRows := 12, 12, 2, 0

	// [7] 60.7 分析：5 笔订单的关联规则与生产数据规模。
	supportMilk, supportMilkBread := 4.0/5.0, 3.0/5.0
	confMilkBread := 3.0 / 4.0
	confMilkBeer := (2.0 / 5.0) / supportMilk // 0.40 / 0.80
	confBeerMilk := (2.0 / 5.0) / (3.0 / 5.0) // 0.40 / 0.60
	rawRows, rawOrders, cleanOrders, prodRules := 21293, 9531, 9465, 8

	fmt.Printf("[1] 分层：1206 - 984 = %d 万元；5 跳预算 %d 分钟；7×4+6 = %d 项，6 硬错误 + 1 告警 → 健康分 %d\n",
		gmvDiff, hops, checks, score)
	fmt.Printf("[2] 数仓四层：ODS %d 行 → DWD %d 单；10-01 毛 %.0f / 净 %.0f / 退款率 %.4f；全量毛 %.0f / 净 %.0f，直查 ODS %.0f，虚高 %.1f%%\n",
		odsRows, dwdOrders, gmv, net, refundRate, totalGMV, totalNet, directODS, inflate)
	fmt.Printf("[3] 湖仓：s1=%d 行 → s4=%d 行；回滚 s1=%d、恢复 s4=%d；过期后快照 %d→%d，当前仍 %d 行\n",
		s1Rows, s4Rows, rollbackRows, restoreRows, snapsBefore, snapsAfter, rowsAfterExpire)
	fmt.Printf("[4] 元数据：%d 表 %d 列 → %d 条表级边；改 ods_orders 影响 %d 个下游（列级 %d 跳）；解析失败边 %d 条、影响面 %d 个，门禁拦住发布\n",
		tables, columns, edges, impact, colImpact, edgesUnresolved, impactUnresolved)
	fmt.Printf("[5] 质量：%d 条规则通过 %d（漏 %.0f%%）；D25 600 行在 3σ 下 %.2fσ，在 MAD 下 %.1f 个稳健标准差；注入 5 个异常 3σ 0/5、MAD 5/5（3 P0 / 2 P1）\n",
		rules, passed, float64(rules-passed)/float64(rules)*100, z25, robustZ)
	fmt.Printf("[6] 权限：%d 行订单，应用层 OR 1=1 返回 %d 行，策略编译参数绑定返回 %d 行；验收 %d/%d 通过；analyst 查 t1 得 %d 行，手机号 138****0001；未设租户 %d 行\n",
		rowsTotal, injectedRows, boundRows, passedCases, cases, analystRows, noTenantRows)
	fmt.Printf("[7] 分析：5 笔订单，support(牛奶,面包)=3/5=%.2f，confidence(牛奶→面包)=3/4=%.2f；confidence(牛奶→啤酒)=%.2f 对 啤酒→牛奶=%.2f；%s 行 → %s 订单（清洗后 %s）→ %d 条规则\n",
		supportMilkBread, confMilkBread, confMilkBeer, confBeerMilk, comma(rawRows), comma(rawOrders), comma(cleanOrders), prodRules)
}
