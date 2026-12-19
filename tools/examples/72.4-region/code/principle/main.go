package main

// 就近接入的最小内核：一张「看得见的地址 → 区域」的表，按最长前缀匹配选入口。
// 生产里这张表在 GSLB 里，查表的输入是 DNS 唯一看得见的东西：解析器 IP，或 ECS 带来的客户端子网。
// 代价一列用的是本节实测的两个量级（同省 8.3 ms / 跨洲 198.3 ms，见 raw/c-rtt-probe.txt），
// 它回答"选错会落到哪个量级"，不是某个节点的精确时延。

import (
	"fmt"
	"net"
)

type route struct {
	cidr   string  // 线路覆盖的网段
	region string  // 落到哪个区域入口
	class  string  // 这一跳的量级：同省 / 跨洲
	rttMs  float64 // 该量级对应的实测中位数
}

var table = []route{
	{"1.2.3.0/24", "cn-north", "同省", 8.3},
	{"5.6.7.0/24", "cn-east", "同省", 8.3},
	{"0.0.0.0/0", "global", "跨洲", 198.3}, // 兜底线路：谁也不认识就回全球入口
}

// lookup 返回命中的线路和选中它的网段：前缀越长越具体，/24 赢过 /0。
func lookup(ip net.IP) (route, string) {
	best, bestOnes, bestCIDR := table[len(table)-1], -1, ""
	for _, r := range table {
		_, netw, err := net.ParseCIDR(r.cidr)
		if err != nil || !netw.Contains(ip) {
			continue
		}
		if ones, _ := netw.Mask.Size(); ones > bestOnes {
			best, bestOnes, bestCIDR = r, ones, r.cidr
		}
	}
	return best, bestCIDR
}

func main() {
	// 左边这一列就是解析时能拿到的地址：带 ECS 时是用户子网，不带 ECS 时只会是解析器自己的地址
	for _, s := range []string{"1.2.3.4", "1.2.3.9", "5.6.7.8", "8.8.8.8", "114.114.114.114"} {
		r, hit := lookup(net.ParseIP(s))
		fmt.Printf("看到的地址 %-16s 命中 %-12s → 区域 %-9s 代价 %5.1f ms（%s）\n", s, hit, r.region, r.rttMs, r.class)
	}
}