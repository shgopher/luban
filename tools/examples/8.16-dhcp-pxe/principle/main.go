// 原理版：把 DHCP 租约与 PXE 引路的四笔账走一遍。
// 纯标准库、不联网、不取时间、不用随机数——给定同样输入，永远同样输出。
package main

import (
	"fmt"
	"net"
	"strings"
)

// sameNet 用掩码按位与判断两个 IP 是否同网段：a&M == b&M。
func sameNet(a, b net.IP, mask net.IPMask) bool {
	return a.Mask(mask).Equal(b.Mask(mask))
}

// nextHop 返回目标该直投还是交网关。网关为空字符串表示没配。
func nextHop(src, dst net.IP, mask net.IPMask, gw string) string {
	if sameNet(src, dst, mask) {
		return "直投：ARP 问目标 " + dst.String()
	}
	if gw == "" {
		return "跨网段：没配网关，包发不出去（不报错）"
	}
	return "跨网段：ARP 问网关 " + gw
}

// leaseTimeline 按 RFC 2131 算 T1/T2：T1=租期 1/2 单播续租，T2=租期 7/8 广播找任一服务器。
func leaseTimeline(lease int) (t1, t2 int) {
	return lease / 2, lease * 7 / 8
}

// pxeParams 从 dhcpd.conf 风格的配置里取出 PXE 引路三样。
// 返回值：next-server、filename，缺哪样都会让空机器卡在引导。
func pxeParams(conf string) (next, file string) {
	for _, line := range strings.Split(conf, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "next-server":
			next = strings.TrimSuffix(f[1], ";")
		case "filename":
			file = strings.Trim(strings.TrimSuffix(f[1], ";"), `"`)
		}
	}
	return
}

func main() {
	mask := net.CIDRMask(24, 32)
	self := net.ParseIP("192.168.1.6")

	fmt.Println("【账1 同网段判定】本机 192.168.1.6，掩码 255.255.255.0（/24）")
	for _, t := range []struct {
		addr string
		gw   string
	}{
		{"192.168.1.200", "192.168.1.1"},
		{"16.158.23.6", ""},
		{"16.158.23.6", "192.168.1.1"},
	} {
		dst := net.ParseIP(t.addr)
		fmt.Printf("  目标 %-15s 网关 %-14s → %s\n", t.addr, t.gw, nextHop(self, dst, mask, t.gw))
	}

	fmt.Println("【账2 DHCP 四包】客户端 MAC=00:11:22:33:44:55，初始无 IP")
	steps := []struct{ pkt, src, dst, carry string }{
		{"Discover", "0.0.0.0:68", "255.255.255.255:67", "MAC，声明我还没有 IP"},
		{"Offer", "192.168.1.1:67", "255.255.255.255:68", "IP 192.168.1.240、掩码、网关、租期，并保留该地址"},
		{"Request", "0.0.0.0:68", "255.255.255.255:67", "MAC + 接受的那份租约 + 服务器地址"},
		{"ACK", "192.168.1.1:67", "255.255.255.255:68", "合法租约与其他配置；此刻才真正拿到地址"},
	}
	for _, s := range steps {
		fmt.Printf("  %-8s %-16s → %-21s %s\n", s.pkt, s.src, s.dst, s.carry)
	}

	fmt.Println("【账3 租期与续租】固定租期 21600 秒（6 小时）")
	lease := 21600
	t1, t2 := leaseTimeline(lease)
	fmt.Printf("  T1 = 租期×1/2 = %d 秒（%d 小时）：单播直达原服务器续租\n", t1, t1/3600)
	fmt.Printf("  T2 = 租期×7/8 = %d 秒（%d 小时 %d 分）：广播找任一服务器\n", t2, t2/3600, (t2%3600)/60)
	fmt.Printf("  过了 %d 秒（100%%）还没续上 → 地址失效，从 Discover 重来\n", lease)

	fmt.Println("【账4 PXE 引路三样】空机器靠 DHCP 多给的两项找到引导文件")
	conf := "  filename \"pxelinux.0\";\n  next-server 192.168.1.180;\n"
	next, file := pxeParams(conf)
	fmt.Printf("  next-server = %s  → 去哪台机器取文件（TFTP）\n", next)
	fmt.Printf("  filename    = %s  → 取哪个文件启动\n", file)
	_, onlyIP := pxeParams("  next-server 192.168.1.180;\n")
	fmt.Printf("  只配 next-server 不配 filename → filename=%q：拿到 IP 却不知道下什么，卡在引导\n", onlyIP)
}
