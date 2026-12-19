// expD：群视频带宽账（纯算式，Go 标准库，不含网络实测）。
// 假设：1080p 单路 3 Mbps；N 人，每人上行 1 路、下行 N-1 路（经 SFU 转发）。
// 跑法：go run ./expD
package main

import "fmt"

const (
	rateMbps       = 3.0  // 1080p30 单路码率（量级假设）
	egressCNYPerGB = 0.70 // 国内云公网出流量量级，元/GB（公开报价量级）
)

func hourGB(mbps float64) float64 { return mbps * 1e6 / 8 * 3600 / 1e9 }

func main() {
	fmt.Println("=== 单路 3.0 Mbps，N 人，SFU 出口 = N*(N-1)*r ===")
	fmt.Printf("%3s | %10s | %10s | %10s | %12s\n", "N", "SFU入口Mbps", "SFU出口Mbps", "服务器合计", "出口GB/小时")
	for _, n := range []int{2, 3, 4, 6, 9, 16, 25, 50} {
		up := float64(n) * rateMbps
		egress := float64(n*(n-1)) * rateMbps
		fmt.Printf("%3d | %10.1f | %10.1f | %10.1f | %12.2f\n", n, up, egress, up+egress, hourGB(egress))
	}

	fmt.Println("\n=== 1v1（N=2）对比 ===")
	fmt.Printf("1v1 经 SFU：入口 %.1f Mbps，出口 %.1f Mbps，合计 %.1f Mbps\n", 6.0, 6.0, 12.0)
	fmt.Printf("9 人经 SFU：入口 %.1f Mbps，出口 %.1f Mbps，合计 %.1f Mbps\n", 27.0, 216.0, 243.0)
	fmt.Printf("服务器流量倍数（N=9 vs N=2）：%.1fx\n", 243.0/12.0)
	fmt.Printf("服务器出口倍数：%.1fx\n", 216.0/6.0)

	fmt.Println("\n=== P2P 全互联（无服务器媒体） ===")
	for _, n := range []int{2, 3, 4, 6, 9} {
		per := float64(n-1) * rateMbps
		fmt.Printf("N=%2d：每客户端上行 %.1f Mbps、下行 %.1f Mbps；全网客户端上行合计 %.1f Mbps\n",
			n, per, per, per*float64(n))
	}

	fmt.Println("\n=== 9 人三种拓扑对比（单路 3.0 Mbps） ===")
	fmt.Printf("%-12s 服务器入口 %7.1f  出口 %7.1f  合计 %7.1f Mbps  出口流量成本 %.2f 元/小时\n",
		"P2P 全互联", 216.0, 0.0, 216.0, 0.0)
	fmt.Printf("%-12s 服务器入口 %7.1f  出口 %7.1f  合计 %7.1f Mbps  出口流量成本 %.2f 元/小时\n",
		"SFU", 27.0, 216.0, 243.0, hourGB(216.0)*egressCNYPerGB)
	fmt.Printf("%-12s 服务器入口 %7.1f  出口 %7.1f  合计 %7.1f Mbps  出口流量成本 %.2f 元/小时\n",
		"MCU(1 路混流)", 27.0, 27.0, 54.0, hourGB(27.0)*egressCNYPerGB)

	fmt.Println("\n=== TURN 中继成本（1v1 双方都经 TURN） ===")
	fmt.Printf("媒体码率 %.1f Mbps/方向；TURN 入口 %.1f、出口 %.1f，TURN 流量合计 %.1f Mbps = %.1fx 媒体码率\n",
		rateMbps, 6.0, 6.0, 12.0, 4.0)
	fmt.Printf("若 1v1 直连 P2P：服务器流量 0；若只有一方经 TURN：TURN 合计 %.1f Mbps\n", 6.0)
}
