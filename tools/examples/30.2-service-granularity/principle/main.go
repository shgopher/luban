// 30.2 原理版：只算数，不装任何组件。
// 输入固定：p=0.999、单跳 1ms、纯计算 50ms、每月 43200 分钟。
// 输出是确定值，不随机器漂移；raw/principle-raw.txt 是本机真实回显。
package main

import (
	"fmt"
	"math"
)

type scenario struct {
	name string
	n, s int // n=关键路径上必须成功的服务数；s=串行跳数
}

func main() {
	scenarios := []scenario{
		{"A 单体（1 个进程）", 1, 0},
		{"B 3 服务串行", 3, 3},
		{"C 8 服务串行", 8, 8},
		{"D 8 服务但并行扇出", 8, 3},
		{"E 5 服务、2 跳（聚合层）", 5, 2},
	}
	const (
		p         = 0.999
		tPerHopMs = 1.0
		monthMin  = 30 * 24 * 60
	)

	fmt.Println("=== 粒度对可用性与延迟的影响（p=0.999，单跳 1ms）===")
	fmt.Printf("%-24s %-4s %-4s %-10s %-12s %-8s\n",
		"方案", "n", "s", "可用性", "月停机(min)", "延迟估计(ms)")
	for _, sc := range scenarios {
		avail := math.Pow(p, float64(sc.n))     // 每个服务独立，全都成功才成功
		downtime := (1 - avail) * monthMin       // 一个月按 43200 分钟算
		fmt.Printf("%-24s %-4d %-4d %-10.4f %-12.1f %-8.1f\n",
			sc.name, sc.n, sc.s, avail, downtime, float64(sc.s)*tPerHopMs)
	}

	c, d := scenarios[2], scenarios[3]
	availC := math.Pow(p, float64(c.n))
	fmt.Println("\n=== 关键结论的量化 ===")
	fmt.Printf("C（串行 8 跳）月停机 %.1f 分钟\n", (1-availC)*monthMin)
	fmt.Printf("D（并行后仍 8 个服务）月停机 %.1f 分钟 —— 与 C 完全相同\n", (1-availC)*monthMin)
	fmt.Printf("D 省下的只是延迟：%.0fms -> %.0fms\n",
		float64(c.s)*tPerHopMs, float64(d.s)*tPerHopMs)

	fmt.Println("\n=== 纯计算 50ms，拆分后每多一跳加 1ms ===")
	for _, k := range []int{1, 2, 4, 100} {
		fmt.Printf("子系统 %3d 个：跨网络 %3d 次，端到端 %3d ms\n", k, k-1, 50+(k-1))
	}

	fmt.Println("\n=== 横向扩展的经验折算（系数是假设，不是实测）===")
	fmt.Printf("10 台理论 10 倍，按 0.8 折算 %.1f 倍；业务复杂再按 0.625 折算 %.1f 倍\n", 10*0.8, 10*0.8*0.625)
	fmt.Printf("2 台理论 10000 次/秒，按 0.8 折算 %.0f 次/秒\n", 10000*0.8)

	target := 0.9995 // 99.95%
	need := math.Pow(target, 1.0/8.0)
	fmt.Println("\n=== 反向题：8 个服务要做到 99.95%，每个服务至少多少 ===")
	fmt.Printf("p = 0.9995^(1/8) = %.5f（约 %.3f%%）\n", need, need*100)
}
