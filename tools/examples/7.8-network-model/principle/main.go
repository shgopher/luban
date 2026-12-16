package main

import (
	"fmt"
	"strings"
)

type peer struct{ ns, app string }

func main() {
	// 账1：CNI 只是规范，flannel 插件把配置改写成内置的 bridge + host-local。
	delegate := "bridge+host-local"
	fmt.Printf("账1 CNI ADD: flannel → %s, ifname=eth0, ip=10.244.1.7/24, mtu=1410\n", delegate)
	fmt.Println("账1 CNI DEL: ok（同一份 delegate 记录用于回收）")

	// 账2：VXLAN 只加外层头，内层 IP 头始终是容器 IP。
	overhead := 14 + 20 + 8 + 8 // 外层以太网 + 外层 IP + UDP + VXLAN
	fmt.Printf("账2 VXLAN: vni=1 udp=4789 outer=172.18.0.2->172.18.0.3 overhead=%dB mtu=1500-%d=%d(cfg=1410)\n",
		overhead, overhead, 1500-overhead)

	// 账3：条目之间是 OR，同一条目里的两个 selector 是 AND。
	// podSelector 单独写时只选「策略所在命名空间」的 Pod，不跨命名空间。
	policyNS := "l78-prod"
	peers := []peer{{"l78-prod", "probe"}, {"l78-prod", "api"}, {"l78-dev", "api"}}
	or, and := []string{}, []string{}
	for _, p := range peers {
		sameNS := p.ns == policyNS
		if p.ns == policyNS || (sameNS && p.app == "api") {
			or = append(or, strings.TrimPrefix(p.ns, "l78-")+"/"+p.app)
		}
		if sameNS && p.app == "api" {
			and = append(and, strings.TrimPrefix(p.ns, "l78-")+"/"+p.app)
		}
	}
	fmt.Println("账3 SCOPE: podSelector 只选策略所在命名空间的 Pod")
	fmt.Printf("账3 OR:  allow=%d [%s]\n", len(or), strings.Join(or, " "))
	fmt.Printf("账3 AND: allow=%d [%s]\n", len(and), strings.Join(and, " "))

	// 账4：ndots 决定短名先试几个搜索域；失败后才查原始名字。
	dots := strings.Count("api.example.com", ".")
	queries := func(ndots int) int {
		if dots < ndots {
			return ndots + 1
		}
		return 1
	}
	fmt.Printf("账4 DNS: api.example.com dots=%d ndots=5 → %d 次查询; ndots=2 → %d 次查询\n",
		dots, queries(5), queries(2))
}
