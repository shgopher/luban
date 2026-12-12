package main

import (
	"fmt"
	"math"
)

// phase 是演练记分卡里的一段：actual 是实测秒数，manual 是其中靠人动作（审批/手工/核对）的秒数。
type phase struct {
	name   string
	actual int
	manual int
}

// pad 按「中文算两列、英文算一列」补齐宽度，让终端里的表格对齐。
func pad(s string, w int) string {
	n := 0
	for _, r := range s {
		if r > 0x2E80 {
			n += 2
		} else {
			n++
		}
	}
	for n < w {
		s += " "
		n++
	}
	return s
}

func verdict(ok bool) string {
	if ok {
		return "达标"
	}
	return "未达标"
}

func main() {
	const rto = 1800 // 目标 RTO：30 分钟 = 1800 秒

	ps := []phase{
		{"检测（告警到认领）", 45, 0},
		{"决策（认领到批准切换）", 620, 480},
		{"资源拉起（备机房扩容）", 300, 60},
		{"数据恢复（挂载 + 回放 binlog）", 240, 0},
		{"验证（5 项校验）", 180, 90},
		{"切流（DNS TTL + 灰度到 100%）", 420, 0},
	}

	total, manualTotal := 0, 0
	bottleneck, bnSec := "", 0
	for _, p := range ps {
		total += p.actual
		manualTotal += p.manual
		if p.actual > bnSec {
			bottleneck, bnSec = p.name, p.actual
		}
	}

	fmt.Println("== 演练记分卡：同城机房整体切换 ==")
	fmt.Printf("%s %8s %8s %8s\n", pad("阶段", 30), "实测(s)", "占比", "人工(s)")
	for _, p := range ps {
		share := float64(p.actual) / float64(total) * 100
		fmt.Printf("%s %8d %7.1f%% %8d\n", pad(p.name, 30), p.actual, share, p.manual)
	}
	fmt.Printf("%s %8d %7.1f%% %8d\n", pad("合计", 30), total, 100.0, manualTotal)

	fmt.Printf("\nRTO 目标 %ds，实测 %ds，差 %+ds → %s\n",
		rto, total, total-rto, verdict(total <= rto))
	fmt.Printf("瓶颈阶段：%s（%ds，占 %.1f%%）\n",
		bottleneck, bnSec, float64(bnSec)/float64(total)*100)

	fmt.Println("\n== 如果压缩人工环节 ==")
	for _, c := range []struct {
		name string
		cut  int
	}{
		{"只删两级审批", 480},
		{"删掉全部人工步骤", manualTotal},
	} {
		after := total - c.cut
		fmt.Printf("%s：%ds → %ds（省 %ds，占原时长 %.1f%%），%s\n",
			pad(c.name, 20), total, after, c.cut,
			float64(c.cut)/float64(total)*100, verdict(after <= rto))
	}

	// 缺陷收敛：N 个潜在缺陷，每轮抓走比例 p，剩下的下一轮继续抓。
	const N, p = 60.0, 0.45
	fmt.Println("\n== 多轮演练的缺陷收敛（N=60，每轮发现率 p=0.45）==")
	fmt.Printf("%s %8s %10s %10s\n", pad("轮次", 8), "发现数", "累计覆盖", "本轮增量")
	prev := 0.0
	for n := 1; n <= 8; n++ {
		found := N * p * math.Pow(1-p, float64(n-1))
		cov := 1 - math.Pow(1-p, float64(n))
		fmt.Printf("%s %8.1f %9.1f%% %9.1fpp\n",
			pad(fmt.Sprintf("第 %d 轮", n), 8), found, cov*100, (cov-prev)*100)
		prev = cov
	}
}
