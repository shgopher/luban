// 37.9 单点与拆分：可复跑的估算程序。
// 两块输出：① k 协调系数下的拆分收益曲线；② 100 万 QPS 的逐层预算。
// 常数都是假设，不是实测值；改 main 顶部的 const 就能重算。
package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// 拆成 n 份后的估算吞吐：理想 n*c，协调税约 k*(n-1)。
func scaled(n, c, k float64) float64 {
	if k == 0 {
		return n * c
	}
	return n * c / (1 + k*(n-1))
}

// 按字符数补空格，让中文列对齐（fmt 的 %-12s 按字节数算，中文会歪）。
func pad(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

const (
	total       = 1_000_000 // 入口 QPS（含静态）
	staticShare = 0.90      // 静态资源占比
	cdnHit      = 0.99      // CDN 命中率
	apiCPUMs    = 8         // 单次 API 的 CPU 耗时
	cores       = 4         // 单机核数
	targetUtil  = 0.60      // 应用目标 CPU 水位
	nginxMax    = 10_000    // 单机 Nginx 反代能力假设
	gatewayUtil = 0.40      // 网关目标水位
	dbPerAPI    = 5         // 每个 API 的 DB 查询次数
	cacheHit    = 0.90      // 缓存挡住的读比例
	dbMaxQPS    = 5_000     // 单分片 DB 能力假设
	redisMax    = 100_000   // 单实例 Redis 能力假设
)

type layer struct {
	name string
	qps  float64
	per  float64
	note string
}

func budget() {
	static := total * staticShare
	dyn := total * (1 - staticShare)
	origin := static*(1-cdnHit) + dyn
	dbQPS := dyn * dbPerAPI * (1 - cacheHit)

	rows := []layer{
		{"网关/Nginx", origin, nginxMax * gatewayUtil, "单机 1 万，按 40% 水位"},
		{"应用", dyn, float64(cores) * targetUtil * 1000 / apiCPUMs, "4 核 60%，单请求 8ms CPU"},
		{"Redis", dyn, redisMax * 0.5, "单实例 10 万，按 50% 水位"},
		{"数据库", dbQPS, dbMaxQPS, "每 API 5 次查询，缓存挡 90%"},
	}

	fmt.Println("二、100 万 QPS 预算（参数是假设，结论看数量级）")
	fmt.Printf("%s %10s %10s %10s  %s\n", pad("层", 12), "承载QPS", "单机能力", "台/片数", "口径")
	for _, r := range rows {
		fmt.Printf("%s %10.0f %10.0f %10.1f  %s\n",
			pad(r.name, 12), r.qps, r.per, r.qps/r.per, r.note)
	}
	fmt.Printf("静态 %.0f，回源 %.0f，动态 %.0f，到源站 %.0f，DB 查询 %.0f\n",
		static, static*(1-cdnHit), dyn, origin, dbQPS)
	fmt.Printf("把 DB 单机能力换成 200 QPS（1 核 2G 默认规格）→ %.0f 个分片\n", dbQPS/200)
}

func main() {
	fmt.Println("一、拆分的收益：C=100 QPS/份，k 是每多一份付出的协调比例（估算模型）")
	fmt.Printf("%s %10s %10s %10s\n", pad("N", 4), "k=0", "k=0.1", "k=1")
	for _, n := range []float64{1, 2, 4, 8, 16} {
		fmt.Printf("%s %10.1f %10.1f %10.1f\n",
			pad(fmt.Sprintf("%.0f", n), 4), scaled(n, 100, 0), scaled(n, 100, 0.1), scaled(n, 100, 1))
	}
	fmt.Println()
	budget()
}
