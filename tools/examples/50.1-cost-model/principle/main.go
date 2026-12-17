// 50.1 原理版：把三支柱的日成本公式跑成一张表（不依赖任何组件）。
//
// 常量：1000 QPS；指标 2 万活跃序列、15s 抓取、2.2B/样本（Prometheus 3.5.0 实测，
// 见正文生产版）；日志 2 条×500B、链路 10 span×500B 为量级假设。
package main

import "fmt"

const (
	qps       = 1000.0 // 稳态 QPS
	secsPerD  = 86400.0
	days      = 30.0
	gb        = 1e9
	reqPerDay = qps * secsPerD
)

func unit(b float64) string { // 自动换单位，避免一屏 0.0 TB
	if b >= 1e12 {
		return fmt.Sprintf("%.2f TB", b/1e12)
	}
	return fmt.Sprintf("%.1f GB", b/gb)
}

func main() {
	fmt.Printf("稳态 %.0f QPS = 每天 %.2f 亿请求\n\n", qps, reqPerDay/1e8)

	// 每请求写入量（落到存储上的字节，已含聚合；不含压缩）
	metricB := 20000 * (secsPerD / 15) * 2.2 / reqPerDay // 2 万活跃序列, 15s 抓取, 2.2B/样本（实测）
	fmt.Println("| 数据形状 | 每请求写入 | 倍数 | 每天原始量 |")
	fmt.Println("|---|---|---|---|")
	row := func(n string, b float64) {
		fmt.Printf("| %s | %.0f B | %.0f× | %s |\n", n, b, b/metricB, unit(b*reqPerDay))
	}
	row("指标（2 万活跃序列）", metricB)
	row("日志（2 条 × 500B）", 1000)
	row("链路（10 span × 500B，全采样）", 5000)
	row("链路（同上，1% 采样）", 50)

	fmt.Println("\n| 30 天存储（压缩 + 副本后） | 量 |")
	fmt.Println("|---|---|")
	fmt.Printf("| 日志（压缩 5×、2 副本） | %s |\n", unit(reqPerDay*1000/5*2*days))
	fmt.Printf("| 链路全采样（压缩 3×） | %s |\n", unit(reqPerDay*5000/3*days))
	fmt.Printf("| 链路 1%% 采样（压缩 3×） | %s |\n", unit(reqPerDay*50/3*days))
	fmt.Printf("| 指标 2 万序列 | %s |\n", unit(20000*(secsPerD/15)*2.2*days))
	fmt.Printf("| 指标 200 万序列（多一个只有 100 取值的标签） | %s |\n", unit(2e6*(secsPerD/15)*2.2*days))
}
