//go:build linux

// 回显服务：收 1 字节原样写回，用来抓三次握手的三个包。
package main

import (
	"flag"
	"fmt"
	"net"
	"time"
)

func main() {
	port := flag.Int("port", 18081, "监听端口")
	dur := flag.Int("dur", 12, "存活秒数")
	flag.Parse()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		panic(err)
	}
	defer ln.Close()
	fmt.Printf("echo listening on %s\n", ln.Addr())
	time.AfterFunc(time.Duration(*dur)*time.Second, func() { ln.Close() })
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			buf := make([]byte, 1)
			for {
				if _, err := c.Read(buf); err != nil {
					return
				}
				c.Write(buf)
			}
		}(c)
	}
}
