// 37.1 垂直扩展与水平扩展的配套算账程序。
// 所有数字都由下面这组假设算出；换云厂商、换机型，假设要重设，结论要重跑。
package main

import (
	"fmt"
	"math"
	"strings"
)

const (
	qpsPerCore = 2000.0 // 单核能力，模型假设
	corePrice  = 0.05   // 美元 / 核·小时，模型假设
	sigma      = 0.05   // USL 串行争用系数
	kappa      = 0.0008 // USL 跨节点一致性系数
	nodeCores  = 8.0    // 水平扩展时每个节点 8 核
	nodeFixed  = 0.35   // 每节点固定成本：负载均衡、控制面、运维
	baseCores  = 8.0    // 这个核数以内近似线性
	decay      = 0.02   // 超过 baseCores 后，每多一核的效率衰减
)

// vertical 算单机吞吐：baseCores 以内线性，之后每多一核整体效率衰减 decay。
// 衰减来自内存带宽共享、NUMA 跨节点访问、锁竞争。
func vertical(c float64) float64 {
	eff := 1.0
	if c > baseCores {
		eff = 1 / (1 + decay*(c-baseCores))
	}
	return c * qpsPerCore * eff
}

// usl 是 Universal Scalability Law 的加速比：分子 N 倍算力，
// 分母一块是串行争用 σ，一块是两两协调 κ。
func usl(n float64) float64 {
	return n / (1 + sigma*(n-1) + kappa*n*(n-1))
}

func horizontal(n float64) float64 { return usl(n) * nodeCores * qpsPerCore }

// vCost 大机器按核数^1.1 计价，hCost 水平按整台算再加每节点固定成本。
func vCost(c float64) float64 { return corePrice * math.Pow(c, 1.10) }
func hCost(n float64) float64 { return n * (nodeCores*corePrice + nodeFixed) }

// need 返回达到目标吞吐的最小配置：垂直按 8 核步进，水平按整台步进。
func need(t float64) (vc, hn float64) {
	for c := nodeCores; c <= 512; c += nodeCores {
		if vertical(c) >= t {
			vc = c
			break
		}
	}
	for n := 1.0; n <= 200; n++ {
		if horizontal(n) >= t {
			hn = n
			break
		}
	}
	return
}

func main() {
	fmt.Printf("一、垂直：每核 %.0f QPS，%.0f 核以上每核效率衰减 %.0f%%\n",
		qpsPerCore, baseCores, decay*100)
	for _, c := range []float64{8, 16, 32, 64, 128, 512} {
		q := vertical(c)
		fmt.Printf("  %4.0f 核 → %8.0f QPS，每千 QPS $%.3f/h\n", c, q, vCost(c)/q*1000)
	}
	fmt.Printf("  c→∞ 极限 → %8.0f QPS\n\n", qpsPerCore/decay)

	fmt.Printf("二、水平：每节点 %.0f 核，σ=%.2f，κ=%.4f（USL）\n", nodeCores, sigma, kappa)
	for _, n := range []float64{1, 2, 4, 8, 16, 32, 48, 64} {
		q := horizontal(n)
		bar := strings.Repeat("#", int(q/5000))
		fmt.Printf("  %2.0f 节点 %-32s %7.0f QPS  单节点 %4.1f%%  每千 QPS $%.3f/h\n",
			n, bar, q, q/(n*nodeCores*qpsPerCore)*100, hCost(n)/q*1000)
	}

	fmt.Printf("\n三、成本：目标吞吐的最便宜配置（$%.2f/核·h，大机 c^1.1，每节点固定 $%.2f/h）\n",
		corePrice, nodeFixed)
	fmt.Printf("%-9s %-20s %-24s %s\n", "目标QPS", "垂直", "水平", "谁更便宜")
	for _, t := range []float64{16000, 32000, 48000, 64000, 128000, 256000} {
		vc, hn := need(t)
		vs, hs := "不可行（超单机上限）", "不可行（超 USL 峰值）"
		verdict := "加机器没用，先拆共享"
		if vc > 0 {
			vs = fmt.Sprintf("%.0f 核 / $%.2f/h", vc, vCost(vc))
		}
		if hn > 0 {
			hs = fmt.Sprintf("%.0f 节点(%.0f核) / $%.2f/h", hn, hn*nodeCores, hCost(hn))
		}
		switch {
		case vc == 0 && hn > 0:
			verdict = "垂直到顶，只能水平"
		case vc > 0 && hn > 0 && vCost(vc) <= hCost(hn):
			verdict = fmt.Sprintf("垂直省 %.0f%%", (hCost(hn)-vCost(vc))/hCost(hn)*100)
		case vc > 0 && hn > 0:
			verdict = fmt.Sprintf("水平省 %.0f%%", (vCost(vc)-hCost(hn))/vCost(vc)*100)
		}
		fmt.Printf("%-9.0f %-20s %-24s %s\n", t, vs, hs, verdict)
	}
}
