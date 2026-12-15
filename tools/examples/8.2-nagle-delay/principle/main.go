// 8.2 原理版：把「窗口 / RTT」「慢启动翻倍」「BDP」「丢包上限」四笔账用整数算清楚。
// 不联网、不读时间、不用随机数：同一份源码在本机与远程逐字一致。
// 单位统一用十进制（KB=1000 B, MB=1e6 B, Gbps=1e9 bit/s），与正文表格口径一致。
package main

import (
	"fmt"
	"math"
)

const (
	mss     = 1460          // 以太网常见单段最大载荷，字节
	initMSS = 10            // Linux 初始拥塞窗口，RFC 6928
	rttMs   = 100           // 示例链路往返时延，毫秒
	g       = 1_000_000_000 // 1 Gbps 的 bit/s
)

func kb(b int64) float64 { return float64(b) / 1000 }
func mb(b int64) float64 { return float64(b) / 1e6 }
func kbs(b int64) string { return fmt.Sprintf("%.2fKB", kb(b)) }
func mbs(b int64) string { return fmt.Sprintf("%.2fMB", mb(b)) }

func main() {
	slowStart()
	bdp()
	windowThroughput()
	mathis()
}

// 1. 慢启动：cwnd 每 RTT 翻倍；「本 RTT 可发」= cwnd × MSS。
func slowStart() {
	fmt.Println("=== 1. 慢启动：10 MSS 起步，每个 RTT 翻倍（RTT=100ms, MSS=1460B）===")
	fmt.Println("RTT次数  cwnd(MSS)  cwnd(B)   本RTT可发   累计耗时")
	for n := 0; n <= 7; n++ {
		win := int64(initMSS << n) // 10,20,40,...,1280 MSS
		by := win * mss
		fmt.Printf("%-7d %-10d %-9d %-9.1fKB %dms\n", n, win, by, kb(by), n*rttMs)
	}
	oneMB := int64(1_000_000)
	n := 0
	for int64(initMSS<<n)*mss < oneMB {
		n++
	}
	// 累计发送量到第几个 RTT 才够 50KB
	cum, rounds := int64(0), 0
	for cum < 50_000 {
		cum += int64(initMSS<<rounds) * mss
		rounds++
	}
	fmt.Printf("-> 单窗口首次 >=1MB 需要 %d 个 RTT = %dms；50KB 的连接要 %d 个 RTT 才发完（前 %d 个 RTT 累计仅 %.1fKB）\n",
		n, n*rttMs, rounds, rounds-1, kb(cum-int64(initMSS<<(rounds-1))*mss))
	fmt.Println()
}

// 2. BDP = 带宽 × RTT，管道里能同时装多少字节。
func bdp() {
	fmt.Println("=== 2. BDP = 带宽 × RTT（单位 KB/MB，十进制）===")
	fmt.Println("带宽       RTT=1ms   RTT=10ms  RTT=50ms  RTT=100ms")
	rtts := []float64{0.001, 0.01, 0.05, 0.1}
	for _, gbps := range []float64{0.1, 1, 10} {
		rateBps := gbps * float64(g) / 8 // bit/s -> byte/s
		fmt.Printf("%-9s ", fmt.Sprintf("%.0fMbps", gbps*1000))
		for _, rtt := range rtts {
			b := rateBps * rtt
			var cell string
			if b >= 1e6 {
				cell = mbs(int64(b))
			} else {
				cell = kbs(int64(b))
			}
			fmt.Printf("%-9s ", cell)
		}
		fmt.Println()
	}
	fmt.Println()
}

// 3. 吞吐上限 = 窗口 / RTT；RTT 固定 100ms。
func windowThroughput() {
	fmt.Println("=== 3. 吞吐 = 窗口 / RTT（RTT=100ms）===")
	fmt.Println("窗口      吞吐上限        占 1Gbps")
	for _, winBy := range []int64{65535, 262144, 1_000_000, 12_500_000} {
		bps := float64(winBy) / (float64(rttMs) / 1000) // byte/s
		mbps := bps * 8 / 1e6
		fmt.Printf("%-9s %-15s %.1f%%\n",
			fmt.Sprintf("%.1fKB", kb(winBy)),
			fmt.Sprintf("%.1fMB/s≈%.1fMbps", bps/1e6, mbps),
			mbps/1000*100)
	}
	fmt.Println("-> 65535B 是 TCP 窗口字段 16bit 的原生上限；不开窗口缩放，100ms 链路就卡在 5Mbps 量级")
	fmt.Println()
}

// 4. Mathis 近似：丢包驱动算法的吞吐天花板 ∝ 1/√p。
func mathis() {
	fmt.Println("=== 4. Mathis 近似：吞吐 = (MSS/RTT) × 1.22/√p（MSS=1460B, RTT=100ms）===")
	fmt.Println("丢包率     √p      1.22/√p   吞吐上限")
	// (MSS/RTT) 换成 Mbps：1460B / 0.1s = 14600 B/s = 116800 bit/s = 0.1168 Mbps
	baseMbps := (float64(mss) / (float64(rttMs) / 1000) * 8) / 1e6
	for _, p := range []float64{0.0001, 0.001, 0.01} {
		root := math.Sqrt(p)
		factor := 1.22 / root
		fmt.Printf("%-9s %-8.4f %-9.2f %.2f Mbps\n",
			fmt.Sprintf("%.2f%%", p*100), root, factor, baseMbps*factor)
	}
	fmt.Println("-> 丢包率从 0.01% 涨到 1%（100 倍），吞吐掉到约 1/10：这就是 1/√p 的含义")
}
