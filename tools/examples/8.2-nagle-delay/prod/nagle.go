// 8.2 生产版：在带 RTT 的真实链路上复现 Nagle + 延迟确认的 40ms 连招。
// 关键前提：Linux 新连接前几个段走 QuickAck（立即 ACK），必须先用暖场包耗尽 QuickAck
// 额度，接收方才会对后续段走延迟确认（TCP_DELACK_MIN≈40ms），连招才会显现。
//
// 用法：
//   nagle.go server <listen-addr>             # 服务端：只收不回（没有数据可捎带 ACK）
//   nagle.go client <server-addr> <mode>
//      warm  = 暖场耗尽 QuickAck 后，两次写 a/b + Nagle（故障复现）
//      warm-nodelay = 同样暖场，两次写 + 关 Nagle（修法对照）
// 输出只含相对毫秒与字节数，不打印墙钟时间，便于本机/远程对拍。
package main

import (
	"fmt"
	"net"
	"os"
	"time"
)

const warmPackets = 20 // 耗尽 QuickAck 默认额度（Linux 典型 16）所需暖场段数

func server(addr string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println("SERVER_LISTEN_ERR", err)
		os.Exit(1)
	}
	defer ln.Close()
	fmt.Println("SERVER_READY", ln.Addr().String())
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			buf := make([]byte, 1)
			total := 0
			var first time.Time
			for {
				n, err := c.Read(buf) // 只收，永不回写 -> 服务端无数据可捎带 ACK
				if n > 0 {
					total++
					if total == warmPackets+1 {
						first = time.Now()
					}
					if total == warmPackets+2 {
						fmt.Printf("SERVER_GAP_A_B=%dms (第%d、%d字节到达间隔)\n",
							time.Since(first).Round(time.Millisecond)/time.Millisecond,
							warmPackets+1, warmPackets+2)
					}
				}
				if err != nil {
					return
				}
			}
		}(c)
	}
}

func client(addr, mode string) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println("CLIENT_DIAL_ERR", err)
		os.Exit(2)
	}
	defer c.Close()
	tc := c.(*net.TCPConn)
	tc.SetNoDelay(false) // 显式开 Nagle，模拟 C/Java 默认客户端（Go 默认 true）

	// 暖场：逐个发小段，让接收方 QuickAck 额度耗尽，转入延迟确认
	for i := 0; i < warmPackets; i++ {
		c.Write([]byte("w"))
		time.Sleep(15 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	fmt.Println("WARM_DONE packets=", warmPackets)

	switch mode {
	case "warm":
		// 故障复现：暖场后两次写，第二个小段被 Nagle 压住，等延迟确认到期
		c.Write([]byte("a"))
		start := time.Now()
		c.Write([]byte("b"))
		fmt.Printf("MODE=warm NODELAY=false SECOND_WRITE_COST=%dms\n",
			time.Since(start).Round(time.Millisecond)/time.Millisecond)
	case "warm-nodelay":
		// 修法：关 Nagle，第二个小段立即发出，服务端 GAP 应回落到 ~RTT
		c.Write([]byte("a"))
		tc.SetNoDelay(true)
		start := time.Now()
		c.Write([]byte("b"))
		fmt.Printf("MODE=warm-nodelay NODELAY=true SECOND_WRITE_COST=%dms\n",
			time.Since(start).Round(time.Millisecond)/time.Millisecond)
	default:
		fmt.Println("UNKNOWN_MODE", mode)
		os.Exit(4)
	}
	time.Sleep(200 * time.Millisecond) // 给服务端打印 GAP 的时间
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("USAGE: nagle.go server <addr> | client <addr> <mode>")
		os.Exit(64)
	}
	if os.Args[1] == "server" {
		server(os.Args[2])
	} else if os.Args[1] == "client" && len(os.Args) >= 4 {
		client(os.Args[2], os.Args[3])
	} else {
		fmt.Println("BAD_ARGS")
		os.Exit(64)
	}
}
