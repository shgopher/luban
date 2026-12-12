package main

import (
	"fmt"
	"sort"
)

// 一次恢复的七个阶段（单位：分钟）。数值取自“同城温备 + 有值班表 + 演练过两次”的典型值，
// 换一种形态主要改“资源就绪/数据恢复”，其余阶段受组织能力影响更大。
type stage struct {
	name  string
	min   float64
	lever string // 压缩手段
}

func main() {
	stages := []stage{
		{"检测（故障发生 → 有人/系统确认）", 3, "心跳 + φ 值自适应超时，把固定 30s 超时换成 2-3 个探测周期"},
		{"决策 / 审批（确认 → 批准切）", 12, "预案 + 值班授权表，把“请示”变成“值班长按预案拍板”"},
		{"资源就绪（机器/网络/依赖）", 5, "预置备环境常驻，容量按故障后 100% 预留"},
		{"数据恢复（重放日志/导数据）", 18, "增量链缩短、并行重放、跳过无用表"},
		{"服务启动与预热（JIT/连接池/缓存）", 6, "预热脚本 + 就绪探针，别让冷 JVM 直接接满流量"},
		{"验证（功能/数据一致/核心链路）", 10, "自动化冒烟集，把人工点页面换成脚本 3 分钟跑完"},
		{"流量切入（DNS/网关/灰度放量）", 4, "压低 DNS TTL 到 60s，网关按 1%→10%→100% 放量"},
	}

	var total float64
	for _, s := range stages {
		total += s.min
	}

	// 一、年停机预算与单次 RTO 上限
	const hoursPerYear = 365 * 24.0
	const incidents = 4.0 // 每年故障次数（不含计划内维护）

	targets := []float64{0.999, 0.9995, 0.9999}
	fmt.Println("【一】年停机预算与单次 RTO 上限（年故障 4 次）")
	fmt.Printf("%-8s %11s %11s %12s %9s\n", "可用性", "年停机预算", "单次上限", "单次上限(分)", "实测 58m")
	for _, a := range targets {
		budgetH := (1 - a) * hoursPerYear
		capH := budgetH / incidents
		verdict := "达标"
		if total > capH*60 {
			verdict = "超支"
		}
		fmt.Printf("%-8s %10.2fh %10.1fm %12.1f %9s\n",
			fmt.Sprintf("%.3f%%", a*100), budgetH, budgetH*60, capH*60, verdict)
	}

	// 二、阶段分解：谁在吃 RTO
	fmt.Printf("\n【二】阶段分解：实测 RTO = %.0f 分钟\n", total)
	fmt.Printf("%-34s %8s %7s %9s  %s\n", "阶段", "耗时(分)", "占比", "累计(分)", "压缩手段")
	sorted := append([]stage(nil), stages...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].min > sorted[j].min })
	var cum float64
	for _, s := range stages {
		cum += s.min
		fmt.Printf("%-34s %6.0f %6.1f%% %7.0f     %s\n", s.name, s.min, s.min/total*100, cum, s.lever)
	}

	// 三、数据恢复到底占多少
	dataPart := stages[3].min
	peoplePart := stages[0].min + stages[1].min + stages[5].min + stages[6].min
	fmt.Printf("\n真正在搬数据/重放日志：%.0f 分钟，占 %.1f%%\n", dataPart, dataPart/total*100)
	fmt.Printf("等人 + 验证 + 切流：%.0f 分钟，占 %.1f%%\n", peoplePart, peoplePart/total*100)

	// 四、把最大的三段各压一半，能换来什么
	fmt.Println("\n【三】按阶段压缩后的 RTO（每段只压到一半）")
	for _, s := range sorted[:3] {
		saved := s.min / 2
		fmt.Printf("  压 %-30s 省 %4.1f 分 → RTO %.0f 分（年停机 %.1fh，可用性 %.4f%%）\n",
			s.name, saved, total-saved, (total-saved)*incidents/60,
			(1-(total-saved)*incidents/60/hoursPerYear)*100)
	}

	// 五、RPO 的四个来源
	fmt.Println("\n【四】RPO 的四个来源（数值均可推导）")
	// ① 备份周期
	fmt.Printf("① 每日一次全备：RPO = 24.00h（上一次备份到现在）\n")
	// ② 异步复制滞后 = 积压 / 带宽
	fmt.Printf("%-6s %10s %10s %10s\n", "", "积压 1GiB", "积压 4GiB", "积压 16GiB")
	for _, bw := range []float64{200, 50} {
		fmt.Printf("带宽 %3.0fMB/s ", bw)
		for _, g := range []float64{1, 4, 16} {
			fmt.Printf("%9.1fs ", g*1024/bw)
		}
		fmt.Println()
	}
	// ③ 半同步降级瞬间：降级期间提交的事务都在“异步窗口”里
	tps, degradeSec := 3000.0, 60.0
	fmt.Printf("③ 半同步降级 %.0fs、写入 %.0f TPS → 有 %.0f 万条已提交事务处于“无备库确认”状态，备库此刻宕机全丢\n",
		degradeSec, tps, tps*degradeSec/1e4)
	// ④ 人为误删：RPO = 备份保留期；有 PITR 则 RPO≈0，代价是重放时长
	fmt.Printf("④ 无 PITR、每日全备保留 7 天：误删后被发现的时刻决定丢多少，最坏 RPO 24h；\n")
	binlogGB, replayMBps := 50.0, 40.0
	fmt.Printf("   有 binlog PITR（保留 7 天）：RPO≈0，但恢复了 %.0fGB 日志 → RTO 多出 %.0f 分钟\n",
		binlogGB, binlogGB*1024/replayMBps/60)
}
