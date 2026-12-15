// 入口容量模型（原理版）：把三笔账算成机器数，取最紧的那一笔。
// 这是原稿 Python 模型的 Go 等价实现；数字为模型量级，不代表任何真实机器的压测结果。
package main

import (
	"fmt"
	"math"
)

// 单机能力常量：按保守量级估，采购前换成你自己的实测值。
const (
	corePPSKernel = 1_500_000 // 走内核 + conntrack，每核 1–2 Mpps 取 1.5
	corePPSDPDK   = 6_000_000 // DPDK/XDP 纯转发，每核 5–10 Mpps 取 6
	l7QPSPerCore  = 12_500    // 10 万 QPS / 8 核
	connPerGB     = 250_000   // 100 万连接约 4 GB，按 4 KB/连接估
)

type caseDef struct {
	name       string
	pps        uint64
	conns      uint64
	l7qps      uint64
	cores      uint64
	memGB      uint64
	dpdk       bool
}

func nodes(c caseDef) (int, float64, float64, float64) {
	ppsPerCore := uint64(corePPSKernel)
	if c.dpdk {
		ppsPerCore = corePPSDPDK
	}
	byPPS := float64(c.pps) / float64(ppsPerCore) / float64(c.cores)
	byConn := float64(c.conns) / float64(connPerGB*c.memGB)
	byL7 := float64(c.l7qps) / float64(l7QPSPerCore*c.cores)
	need := math.Max(byPPS, math.Max(byConn, byL7))
	return int(math.Ceil(need)), byPPS, byConn, byL7
}

func binder(pps, conn, l7 float64) string {
	switch {
	case pps >= conn && pps >= l7:
		return "PPS"
	case conn >= pps && conn >= l7:
		return "连接"
	default:
		return "L7"
	}
}

func main() {
	fmt.Println("单机基线：8 核 16 GB；内核 1.5 Mpps/核，DPDK 6 Mpps/核，L7 12.5k QPS/核，25 万连接/GB")
	fmt.Println("机器数 = ceil( max(包速率账, 连接账, L7 账) )；取最紧的一笔")
	cases := []caseDef{
		{"小包纯转发", 60_000_000, 1_000_000, 0, 8, 16, false},
		{"HTTPS 十万 QPS", 6_000_000, 2_000_000, 100_000, 8, 16, false},
		{"长连接推送", 3_000_000, 16_000_000, 0, 8, 16, false},
		{"DPDK 大包转发", 240_000_000, 2_000_000, 0, 8, 16, true},
	}
	for _, c := range cases {
		n, pps, conn, l7 := nodes(c)
		fmt.Printf("%s：PPS 账 %.2f 台 / 连接账 %.2f 台 / L7 账 %.2f 台 → %d 台（卡在%s）\n",
			c.name, pps, conn, l7, n, binder(pps, conn, l7))
	}
}
