// 第 8 章概论的五笔整数账：只做整数与定长字符串运算，不联网、不取系统时间、不用随机数。
// 输入全部钉死，本机与任意 Go 1.21+ 环境输出逐字一致。
package main

import "fmt"

func main() {
	// 账 1：一次请求的固定成本。RTT 40ms，握手 1 RTT，TLS 1.3 再 1 RTT。
	rttMS := 40
	fixedMS := 2 * rttMS
	serialMS := 100 * fixedMS
	reuseMS := 10*fixedMS + 90*rttMS // 建连仍付 2 RTT，之后每个请求 1 RTT
	fmt.Printf("账1 RTT=%dms 握手+TLS=%dms 100请求全新建=%dms 10连接复用=%dms 省=%dms\n",
		rttMS, fixedMS, serialMS, reuseMS, serialMS-reuseMS)

	// 账 2：带宽够也填不满。吞吐 = min(cwnd,rwnd)/RTT。
	mss, cwndPkt, rwnd := 1460, 10, 65535
	cwnd := mss * cwndPkt
	limit := cwnd
	if rwnd < limit {
		limit = rwnd
	}
	bps := limit * 1000 / rttMS // 字节/秒
	fmt.Printf("账2 cwnd=%d rwnd=%d 取小=%d RTT=%dms 吞吐=%dB/s=%.2fMbit/s\n",
		cwnd, rwnd, limit, rttMS, bps, float64(bps)*8/1e6)

	// 账 3：TIME_WAIT 占端口。60 秒 × 每秒新建数，对照可用临时端口数。
	twSeconds, rate := 60, 1000
	tw := twSeconds * rate
	ports := 60999 - 32768 + 1
	fmt.Printf("账3 临时端口=%d 60秒×%d/s=%d 是否超端口=%t\n", ports, rate, tw, tw > ports)

	// 账 4：TTL 缓存分层。每层缓存 TTL 内不回源，四层串行最坏叠加。
	ttl := 60
	for layers := 1; layers <= 4; layers++ {
		fmt.Printf("账4 缓存层=%d TTL=%ds 最坏可见延迟=%ds\n", layers, ttl, layers*ttl)
	}

	// 账 5：租户号与隧道数。12 位 VLAN 与 24 位 VNI 的容量差。
	vlan, vni := 1<<12, 1<<24
	n := 10
	tunnels := n * (n - 1) / 2
	fmt.Printf("账5 VLAN=%d VNI=%d 倍数=%d %d个网络两两建GRE=%d条\n",
		vlan, vni, vni/vlan, n, tunnels)
}
