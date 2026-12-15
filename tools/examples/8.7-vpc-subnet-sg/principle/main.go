package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
)

// 给定 CIDR，算地址总数、AWS 风格保留 5 个后的可用 IP、末地址。
func cidrInfo(s string) (total, usable uint64, last string) {
	p := netip.MustParsePrefix(s)
	bits := 32 - p.Bits()
	total = uint64(1) << bits
	usable = total - 5
	a := p.Addr().As4()
	n := binary.BigEndian.Uint32(a[:])
	n |= (uint32(1) << bits) - 1
	last = netip.AddrFrom4([4]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}).String()
	return
}

func main() {
	type row struct {
		cidr string
		note string
	}
	rows := []row{
		{"10.0.0.0/16", "整个 VPC"},
		{"10.0.1.0/24", "业务子网"},
		{"10.0.2.0/28", "小子网（不够 Pod 用）"},
	}
	fmt.Println("CIDR           总数   可用(保留5)  末地址           说明")
	for _, r := range rows {
		total, usable, last := cidrInfo(r.cidr)
		fmt.Printf("%-15s %6d %8d   %-15s %s\n", r.cidr, total, usable, last, r.note)
	}

	// 重叠判断：一个网段的起地址或末地址落在另一个网段里。
	a := netip.MustParsePrefix("192.168.0.0/16")
	b := netip.MustParsePrefix("192.168.10.0/24")
	_, _, aLast := cidrInfo(a.String())
	_, _, bLast := cidrInfo(b.String())
	overlap := a.Contains(b.Addr()) || a.Contains(netip.MustParseAddr(bLast)) ||
		b.Contains(a.Addr()) || b.Contains(netip.MustParseAddr(aLast))
	fmt.Printf("\n192.168.0.0/16 与 192.168.10.0/24 重叠：%v（VPN/对等连接无法同时路由）\n", overlap)
	fmt.Println("注：末地址按网络位的全 1 计算；可用数按 AWS 每子网保留 5 个地址。")
}
