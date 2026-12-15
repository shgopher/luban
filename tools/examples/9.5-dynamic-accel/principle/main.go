// 动态加速的原理版：把一次请求的耗时拆成「建连 + 请求 + 源站处理」三段，
// 用整数毫秒手算对齐正文，再比较「直连/边缘」「复用/不复用」的累计差。
// 全部整数运算，无外部依赖，go run main.go 即可复现。
package main

import "fmt"

// ttfb 返回一次请求的 (建连耗时, 请求+处理耗时, 合计)，单位 ms。
// rtt: 往返时延；dns: DNS 解析固定耗时；server: 源站处理耗时。
// reuse=true 表示这条请求复用了已建好的连接，不再付建连钱。
//
// 建连段沿用 TLS 1.2 口径：DNS(固定) + TCP(1 个 RTT) + TLS(2 个 RTT)。
// 请求段 = 请求下行各 1 个 RTT（这里合并记 1 个）+ 源站处理。
func ttfb(rtt, dns, server int, reuse bool) (handshake, request, total int) {
	if !reuse {
		handshake = dns + rtt + 2*rtt // DNS + TCP + TLS
	}
	request = rtt + server // 1 个请求往返 + 源站处理
	return handshake, request, handshake + request
}

// cumulative 算 n 次请求累计耗时：复用时只有第 1 次付建连，其余复用。
func cumulative(rtt, dns, server, n int, reuse bool) int {
	sum := 0
	for i := 0; i < n; i++ {
		h, r, _ := ttfb(rtt, dns, server, reuse && i > 0)
		sum += h + r
	}
	return sum
}

func main() {
	const dns, server, n = 20, 80, 10
	fmt.Printf("%-14s %6s %6s %9s %11s\n", "场景", "建连", "请求", "单次TTFB", "10次累计")
	cases := []struct {
		name  string
		rtt   int
		reuse bool
	}{
		{"直连·不复用", 30, false},
		{"直连·复用", 30, true},
		{"边缘·不复用", 10, false},
		{"边缘·复用", 10, true},
	}
	for _, c := range cases {
		h, r, total := ttfb(c.rtt, dns, server, false) // 单次都按「首次建连」展示
		cum := cumulative(c.rtt, dns, server, n, c.reuse)
		fmt.Printf("%-14s %6d %6d %9d %11d\n", c.name, h, r, total, cum)
	}

	base := cumulative(30, dns, server, n, false)
	best := cumulative(10, dns, server, n, true)
	fmt.Printf("\n直连不复用→边缘复用：10 次累计 %dms → %dms，省 %dms\n", base, best, base-best)
	h10 := 10 * (dns + 30 + 2*30) // 直连不复用，10 次都付的建连钱
	fmt.Printf("其中纯建连浪费：直连不复用 10 次共 %dms 全花在握手上\n", h10)
	fmt.Printf("单次对齐正文：直连(30ms RTT)=%dms，边缘(10ms RTT)=%dms\n",
		dns+30+2*30+30+server, dns+10+2*10+10+server)
}
