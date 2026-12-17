spawn ssh -o StrictHostKeyChecking=no -o ConnectTimeout=20 root@189.24.91.75 cat /root/luban593/tools/examples/59.3-metric-traps/principle/main.go
package main

import (
	"fmt"
	"math"
)

func pct(before, after int) float64 {
	return float64(after-before) / float64(before) * 100
}

func main() {
	// 一个季度真实存在 120 个缺陷：S1=12（最严重）、S2=36、S3=72。
	const s1, s2, s3 = 12, 36, 72
	trueTotal := s1 + s2 + s3

	// 考核“缺陷数 / 严重缺陷数”后出现的三类动作；取最接近的整数。
	downgradeS2 := int(math.Round(s2 * 0.30)) // 36*0.30=10.8 -> 11
	hideS3 := int(math.Round(s3 * 0.20))      // 72*0.20=14.4 -> 14
	downgradeS1 := int(math.Round(s1 * 0.10)) // 12*0.10=1.2  -> 1

	afterS1 := s1 - downgradeS1
	afterS2 := s2 - downgradeS2 + downgradeS1
	afterS3 := s3 - hideS3 + downgradeS2
	reported := afterS1 + afterS2 + afterS3
	severe := afterS1 + afterS2

	// 被藏起来的 14 个 S3 中，25% 在后续版本以逃逸缺陷回来。
	escapeNew := int(math.Round(float64(hideS3) * 0.25)) // 3.5 -> 4
	incidentNew := int(math.Round(float64(escapeNew) / 3))
	reopenNew := int(math.Round(float64(escapeNew) * 0.8))
	const baseEscape, baseIncident, baseReopen = 8, 2, 5

	fmt.Println("=== 缺陷数考核：一个季度前后 ===")
	row := func(name string, before, after int, note string) {
		fmt.Printf("%s：%d -> %d（%+.0f%%）%s\n", name, before, after, pct(before, after), note)
	}
	row("报表缺陷总数", trueTotal, reported, "——只改口径")
	row("严重缺陷 S1+S2", s1+s2, severe, "——S2 降级、S1 降级")
	row("逃逸缺陷", baseEscape, baseEscape+escapeNew, "——发布后才发现")
	row("重开缺陷", baseReopen, baseReopen+reopenNew, "——没修干净就关单")
	row("线上 P2 事故", baseIncident, baseIncident+incidentNew, "——藏问题的代价")
	row("独立审计缺陷", trueTotal, trueTotal, "——不参与考核")
	fmt.Printf("动作：%d 个 S2 降级、%d 个 S1 降级、%d 个 S3 不报；其中 %d 个变成逃逸缺陷\n\n",
		downgradeS2, downgradeS1, hideS3, escapeNew)

	fmt.Println("=== 部署频率考核：把一次发布拆成三次 ===")
	fmt.Println("部署次数/周：12 -> 34；每次部署变更数：3.0 -> 1.1")
	fmt.Println("前置时间中位：22h -> 9h；变更失败率：9% -> 9%")
	fmt.Println("结论：吞吐指标变好，稳定性没变，用户拿到的功能没多")
}
EXIT=0
