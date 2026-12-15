// 两个内部地址用同一个源端口连同一个外部端点，验证 NAT 用不同外部端口区分它们。
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

func main() {
	server := flag.String("server", "198.51.100.2:19093", "外部服务端")
	locals := flag.String("locals", "10.88.0.2:19090,10.88.0.3:19090", "两个内部端点")
	flag.Parse()
	list := strings.Split(*locals, ",")
	conns := make([]net.Conn, 0, len(list))
	for _, addr := range list {
		l, err := net.ResolveTCPAddr("tcp", addr)
		if err != nil {
			panic(err)
		}
		c, err := net.DialTCP("tcp", l, mustResolve(*server))
		if err != nil {
			fmt.Printf("dial %s 失败: %v\n", addr, err)
			return
		}
		defer c.Close()
		conns = append(conns, c)
	}
	for i, c := range conns {
		tag := fmt.Sprintf("pat%d", i+1)
		fmt.Fprintf(c, "GET / HTTP/1.0\r\nHost: x\r\nX-Tag: %s\r\n\r\n", tag)
	}
	for i, c := range conns {
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		b, err := io.ReadAll(c)
		if err != nil {
			fmt.Printf("read pat%d: %v\n", i+1, err)
			continue
		}
		body := strings.TrimSpace(strings.SplitN(string(b), "\r\n\r\n", 2)[1])
		fmt.Printf("本地 %s -> %s\n", list[i], body)
	}
}

func mustResolve(addr string) *net.TCPAddr {
	a, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		panic(err)
	}
	return a
}
