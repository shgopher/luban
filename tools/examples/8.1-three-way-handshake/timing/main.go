package main

import (
	"fmt"
	"io"
	"net"
	"time"
)

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer ln.Close()

	go func() {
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
	}()

	const n = 20
	var dialSum, echoSum time.Duration
	for i := 0; i < n; i++ {
		t0 := time.Now()
		c, err := net.Dial("tcp", ln.Addr().String()) // 含三次握手
		t1 := time.Now()
		if err != nil {
			panic(err)
		}
		c.Write([]byte("x"))
		io.ReadFull(c, make([]byte, 1)) // 一次请求-响应 = 1 RTT
		t2 := time.Now()
		c.Close()
		dialSum += t1.Sub(t0)
		echoSum += t2.Sub(t1)
	}
	fmt.Printf("握手平均 %v，一次回环 echo 平均 %v，倍数 %.2f\n", dialSum/n, echoSum/n, float64(dialSum)/float64(echoSum))
}
