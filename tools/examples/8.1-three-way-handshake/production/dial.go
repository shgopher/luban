//go:build linux

// 客户端：once 抓一次握手；flood 并发连接并保活；syn/refused/udp 走失败路径。
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: dial <once|flood|syn|refused|udp> [addr] [n]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "once":
		addr := os.Args[2]
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		fmt.Printf("dial %s err=%v\n", addr, err)
		if err == nil {
			defer c.Close()
			c.Write([]byte("x"))
			buf := make([]byte, 1)
			_, err = io.ReadFull(c, buf)
			fmt.Printf("echo=%q err=%v\n", buf, err)
		}
	case "flood":
		addr := os.Args[2]
		n, _ := strconv.Atoi(os.Args[3])
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok, fail := 0, 0
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := net.DialTimeout("tcp", addr, 1500*time.Millisecond)
				mu.Lock()
				if err == nil {
					ok++
				} else {
					fail++
				}
				mu.Unlock()
				if err == nil {
					time.Sleep(2 * time.Second)
					c.Close()
				}
			}()
		}
		wg.Wait()
		fmt.Printf("concurrent dials=%d ok=%d fail=%d (held 2s)\n", n, ok, fail)
	case "syn":
		// 192.0.2.0/24 是 TEST-NET-1，不可路由；默认 tcp_syn_retries=6。
		t0 := time.Now()
		c, err := net.DialTimeout("tcp", "192.0.2.1:9", 3*time.Second)
		fmt.Printf("SYN to 192.0.2.1:9 err=%v elapsed=%v\n", err, time.Since(t0))
		if err == nil {
			c.Close()
		}
	case "refused":
		c, err := net.DialTimeout("tcp", "127.0.0.1:19999", time.Second)
		fmt.Printf("TCP to unused port err=%v\n", err)
		if err == nil {
			c.Close()
		}
	case "udp":
		c, err := net.Dial("udp", "127.0.0.1:19999")
		if err != nil {
			panic(err)
		}
		defer c.Close()
		c.Write([]byte("x"))
		c.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 64)
		_, err = c.Read(buf)
		fmt.Printf("UDP to unused port, second read err=%v\n", err)
	}
}
