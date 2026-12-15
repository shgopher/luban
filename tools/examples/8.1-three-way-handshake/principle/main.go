package main

import "fmt"

// 三次握手的确定性账：给定 x、y，确认号 = 期望收到的下一个字节。
func main() {
	const x, y = 1000, 5000
	fmt.Println("== 三次握手的序号账（SYN 占一个序号，ACK 不占）==")
	fmt.Printf("① SYN      seq=%d\n", x)
	fmt.Printf("② SYN+ACK  seq=%d ack=%d（=x+1）\n", y, x+1)
	fmt.Printf("③ ACK          ack=%d（=y+1）\n", y+1)
	fmt.Printf("第一个数据字节   seq=%d\n", x+1)

	fmt.Println("== MSS 账（以太网，不计选项）==")
	const mtu, ipHdr, tcpHdr = 1500, 20, 20
	fmt.Printf("MSS = MTU - IP头 - TCP头 = %d - %d - %d = %d\n", mtu, ipHdr, tcpHdr, mtu-ipHdr-tcpHdr)
	fmt.Printf("带 12 字节时间戳选项后的可用载荷 = %d\n", mtu-ipHdr-tcpHdr-12)

	fmt.Println("== 短连接开销外推（1 RTT 握手 + 1 RTT TLS1.3 + 1 RTT 请求响应）==")
	for _, rtt := range []float64{0.5, 2, 30, 180} {
		fmt.Printf("RTT=%5.1f ms → 单连接协议开销 %5.1f ms\n", rtt, 3*rtt)
	}
}
