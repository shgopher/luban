package main

import "fmt"

// 原理版：把「握手花几个 RTT、证书链为什么失败、0-RTT 为什么会被重放」
// 做成给定输入就能手算的三笔账。不联网、不取系统时间、不用随机数。
const rtt = 150 // 跨洲链路单次往返 150ms

func handshake(label string, rounds int, early bool) {
	cost := rounds * rtt
	fmt.Printf("%-20s 往返=%d 握手耗时=%3dms", label, rounds, cost)
	if early {
		fmt.Print("  首包数据=0-RTT（可被重放）")
	}
	fmt.Println()
}

func verifyChain(name string, sentIntermediate, clientHasRoot, canFetchAIA bool) {
	// 校验通过有两条路：服务端下发完整链，或客户端能自己联网补齐中间证书。
	ok := clientHasRoot && (sentIntermediate || canFetchAIA)
	result := "失败"
	if ok {
		result = "通过"
	}
	fmt.Printf("%-14s 下发中间=%-5t 有根=%-5t 能补链=%-5t → %s\n",
		name, sentIntermediate, clientHasRoot, canFetchAIA, result)
}

func main() {
	fmt.Printf("固定输入：RTT=%dms，客户端信任库内置根 CA\n\n", rtt)
	handshake("TLS 1.2 完整握手", 2, false)
	handshake("TLS 1.2 会话复用", 1, false)
	handshake("TLS 1.3 完整握手", 1, false)
	handshake("TLS 1.3 PSK 0-RTT", 1, true)

	fmt.Println()
	verifyChain("完整链", true, true, false)
	verifyChain("缺中间·Go", false, true, false)
	verifyChain("缺中间·浏览器", false, true, true)
	verifyChain("私有CA未装根", true, false, false)

	fmt.Println()
	fmt.Println("0-RTT 重放：攻击者把首包复制 1 次再发一遍")
	fmt.Printf("  下单请求执行次数 = %d（GET 无副作用，写请求会重复扣款）\n", 2)
}
