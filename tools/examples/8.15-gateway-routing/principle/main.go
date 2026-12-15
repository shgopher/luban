// 原理版：不联网、不取时间、不用随机数。只演示网关与路由四笔确定性的账。
// 跑法：go run main.go
package main

import (
	"fmt"
	"net"
)

// sameNet 用掩码按位与判断两个 IP 是否同网段：a&M == b&M。
func sameNet(a, b net.IP, mask net.IPMask) bool {
	return a.Mask(mask).Equal(b.Mask(mask))
}

// hop 表示一跳里帧离开某个出口时的三层/二层地址。
type hop struct {
	stage string
	srcIP string
	dstIP string
	dstMAC string
}

func main() {
	local := net.ParseIP("192.168.1.101")
	gw := net.ParseIP("192.168.1.1")
	_, n, _ := net.ParseCIDR("192.168.1.101/24")
	mask := net.IP(n.Mask).String()

	// 账1：同网段判定 —— IP 与掩码按位与，相等就是同网段。
	fmt.Println("【账1 同网段判定】本机 192.168.1.101 掩码", mask)
	for _, t := range []string{"192.168.1.50", "192.168.4.101"} {
		if sameNet(local, net.ParseIP(t), n.Mask) {
			fmt.Printf("  %-15s M&掩码 = 192.168.1.0 = 本机 → ARP 问目标 %s\n", t, t)
		} else {
			fmt.Printf("  %-15s M&掩码 ≠ 本机          → ARP 问网关 %s\n", t, gw)
		}
	}

	// 账2：转发网关 —— IP 头全程不变，MAC 每段换。
	hops := []hop{
		{"主机→网关A", "192.168.1.101", "192.168.4.101", "AA:AA(网关A)"},
		{"网关A→网关B", "192.168.1.101", "192.168.4.101", "BB:BB(网关B)"},
		{"网关B→目标", "192.168.1.101", "192.168.4.101", "CC:CC(目标主机)"},
	}
	fmt.Println("【账2 转发网关】目的 IP 始终是 192.168.4.101，MAC 逐段换")
	for _, h := range hops {
		fmt.Printf("  %-12s IP %s→%s  目的MAC=%s\n", h.stage, h.srcIP, h.dstIP, h.dstMAC)
	}

	// 账3：NAT 网关 —— 两侧地址撞车，源 IP 在网关被改写并留下映射。
	fmt.Println("【账3 NAT 网关】两侧都是 192.168.1.101，网关改写源 IP")
	fmt.Println("  去程 192.168.1.101:5566 → 网关改写源为 192.168.56.1:62001")
	fmt.Println("  映射 192.168.56.1:62001 ⇄ 192.168.1.101:5566（记在网关内存里）")
	fmt.Println("  回程目的 192.168.56.1:62001 → 网关按映射改回 192.168.1.101:5566")

	// 账4：坏消息逐轮 +1 —— D 挂掉后，A/B 互相"喂"距离，计数到无穷。
	fmt.Println("【账4 坏消息计数到无穷】A—B—C—D，D 挂，C 直连先知道")
	c, b, a := 1, 2, 3 // 正常时各自到 D 的距离
	fmt.Printf("  正常      C=%d B=%d A=%d\n", c, b, a)
	c = 16 // ∞：RIP 用 16 表示不可达
	fmt.Printf("  D 刚断    C=%d B=%d A=%d\n", c, b, a)
	for round := 1; round <= 3; round++ {
		c = b + 1 // C 听 B 说"我到 D 是 b"，经 B 就是 b+1
		b = c + 1 // B 听 C 更新后的值又 +1（同一轮先后传递）
		fmt.Printf("  第 %d 轮    C=%d B=%d A=%d\n", round, c, b, a)
	}
	fmt.Println("  → 谁都没见 D 真的没了，距离交替 +1，直到超过 15 才判不可达")
}
